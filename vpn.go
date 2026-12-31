package main

// OpenVPN for the web view's Setup tab: pick a .ovpn profile, connect, and the
// tunnel is up for everything on this machine, including commands and terminals
// run from here.
//
// openvpn needs root. Unless PhantomDeck already runs as root it is started
// through pkexec, so the desktop's own password dialog asks and the password
// never passes through this program (sudo -n is the fallback without a desktop).
// It is then driven over its management socket, which lets the unprivileged
// server read its state, answer credential prompts, and disconnect it.

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	vpnMaxProfile = 512 << 10
	vpnLogLines   = 200
)

// vpnProfile is one .ovpn file the page may connect with. Imported marks the
// ones PhantomDeck stored itself (and so may delete).
type vpnProfile struct {
	Path     string `json:"path"`
	Name     string `json:"name"`
	Imported bool   `json:"imported"`
}

func vpnImportDir() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return sharedProjectsDir + "-vpn"
	}
	return filepath.Join(dir, sharedProjectsDir, "vpn")
}

// listVPNProfiles finds imported profiles plus those in the usual places.
func listVPNProfiles() []vpnProfile {
	dirs := []string{vpnImportDir()}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, "VPN"), filepath.Join(home, "vpn"), filepath.Join(home, "Downloads"))
	}
	out := []vpnProfile{}
	for i, d := range dirs {
		entries, _ := os.ReadDir(d)
		var found []vpnProfile
		for _, e := range entries {
			if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".ovpn") {
				continue
			}
			found = append(found, vpnProfile{Path: filepath.Join(d, e.Name()), Name: e.Name(), Imported: i == 0})
		}
		sort.Slice(found, func(a, b int) bool { return found[a].Name < found[b].Name })
		out = append(out, found...)
	}
	return out
}

// findVPNProfile resolves a path from the page, accepting only listed profiles.
func findVPNProfile(path string) (vpnProfile, bool) {
	for _, p := range listVPNProfiles() {
		if p.Path == path {
			return p, true
		}
	}
	return vpnProfile{}, false
}

// vpnUnsafe are the directives that would make the root openvpn process run a
// program, load a library, read another config, or write a file of the
// profile's choosing. Lab and provider profiles have no need for them.
var vpnUnsafe = map[string]bool{
	"up": true, "down": true, "route-up": true, "route-pre-down": true, "ipchange": true,
	"tls-verify": true, "tls-crypt-v2-verify": true, "auth-user-pass-verify": true,
	"client-connect": true, "client-disconnect": true, "client-crresponse": true,
	"learn-address": true, "dns-updown": true, "iproute": true, "script-security": true,
	"plugin": true, "engine": true, "providers": true, "pkcs11-providers": true,
	"config": true, "cd": true, "chroot": true, "daemon": true, "log": true, "log-append": true,
	"status": true, "writepid": true, "tmp-dir": true, "replay-persist": true,
	"ifconfig-pool-persist": true, "tls-export-cert": true,
}

// checkVPNProfile rejects a profile that uses any vpnUnsafe directive.
func checkVPNProfile(data []byte) error {
	clean := strings.NewReplacer(`"`, "", `'`, "", `\`, "")
	for i, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(clean.Replace(strings.TrimPrefix(line, "\ufeff")))
		// "setenv opt X" is openvpn's way of writing "X, if supported".
		for len(f) > 2 && strings.TrimPrefix(f[0], "--") == "setenv" && f[1] == "opt" {
			f = f[2:]
		}
		if len(f) == 0 {
			continue
		}
		d := strings.TrimPrefix(f[0], "--")
		if vpnUnsafe[d] || strings.HasPrefix(d, "management") {
			return fmt.Errorf("line %d uses %q, which PhantomDeck won't run as root", i+1, d)
		}
	}
	return nil
}

// vpnStatus is what the page sees.
type vpnStatus struct {
	State   string   `json:"state"` // off | starting | auth | connecting | connected | stopping
	Profile string   `json:"profile"`
	IP      string   `json:"ip"`
	Remote  string   `json:"remote"`
	Need    string   `json:"need"` // credential openvpn is waiting for: "Auth", "Private Key", …
	NeedUsr bool     `json:"needUser"`
	Error   string   `json:"error"`
	Log     []string `json:"log"`
}

type vpnManager struct {
	mu   sync.Mutex
	st   vpnStatus
	cmd  *exec.Cmd
	conn net.Conn
	done chan struct{} // closed once the current openvpn has exited
}

var vpn = &vpnManager{st: vpnStatus{State: "off"}}

func (v *vpnManager) status() vpnStatus {
	v.mu.Lock()
	defer v.mu.Unlock()
	s := v.st
	s.Log = append([]string{}, v.st.Log...)
	return s
}

// vpnCommand builds the argv prefix that gets openvpn root.
func vpnCommand(bin string, args []string) (*exec.Cmd, error) {
	if os.Geteuid() == 0 {
		return exec.Command(bin, args...), nil
	}
	if os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != "" {
		if p, err := exec.LookPath("pkexec"); err == nil {
			return exec.Command(p, append([]string{bin}, args...)...), nil
		}
	}
	if s, err := exec.LookPath("sudo"); err == nil && exec.Command(s, "-n", "true").Run() == nil {
		return exec.Command(s, append([]string{"-n", bin}, args...)...), nil
	}
	return nil, errors.New("openvpn needs root and no password dialog is available; run PhantomDeck from your desktop, or run `sudo -v` in the same terminal first")
}

// findOpenVPN also looks in the sbin dirs, which may be missing from PATH.
func findOpenVPN() (string, error) {
	if p, err := exec.LookPath("openvpn"); err == nil {
		return filepath.Abs(p)
	}
	for _, p := range []string{"/usr/sbin/openvpn", "/usr/local/sbin/openvpn"} {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", errors.New("openvpn is not installed")
}

func (v *vpnManager) connect(p vpnProfile) error {
	data, err := os.ReadFile(p.Path)
	if err != nil {
		return err
	}
	if err := checkVPNProfile(data); err != nil {
		return err
	}
	bin, err := findOpenVPN()
	if err != nil {
		return err
	}
	me, err := user.Current()
	if err != nil {
		return err
	}

	v.mu.Lock()
	defer v.mu.Unlock()
	if v.st.State != "off" {
		return errors.New("already connected or connecting; disconnect first")
	}

	// Private dir for the socket and the exact bytes checked above.
	dir, err := os.MkdirTemp(os.Getenv("XDG_RUNTIME_DIR"), "phantomdeck-vpn-")
	if err != nil {
		return err
	}
	conf, sock := filepath.Join(dir, "profile.ovpn"), filepath.Join(dir, "mgmt.sock")
	if err := os.WriteFile(conf, data, 0o600); err != nil {
		os.RemoveAll(dir)
		return err
	}
	// --cd keeps relative ca/cert/key paths working; script-security comes last
	// so nothing in the profile can loosen it.
	cmd, err := vpnCommand(bin, []string{
		"--cd", filepath.Dir(p.Path), "--config", conf,
		"--management", sock, "unix", "--management-client-user", me.Username,
		"--management-query-passwords", "--suppress-timestamps", "--script-security", "1",
	})
	if err != nil {
		os.RemoveAll(dir)
		return err
	}
	detach(cmd) // ctrl+c on the server must reach openvpn as a clean disconnect
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	if err := cmd.Start(); err != nil {
		os.RemoveAll(dir)
		return err
	}

	done := make(chan struct{})
	v.cmd, v.conn, v.done = cmd, nil, done
	v.st = vpnStatus{State: "starting", Profile: p.Name}

	logDone := make(chan struct{})
	go func() {
		defer close(logDone)
		sc := bufio.NewScanner(pr)
		sc.Buffer(nil, 1<<20)
		for sc.Scan() {
			v.addLog(sc.Text())
		}
		io.Copy(io.Discard, pr) // never block openvpn on an over-long line
	}()
	go v.manage(sock, done)
	go func() {
		err := cmd.Wait()
		pw.Close()
		<-logDone
		os.RemoveAll(dir)
		v.exited(err)
		close(done)
	}()
	return nil
}

func (v *vpnManager) addLog(line string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.st.Log = append(v.st.Log, line)
	if n := len(v.st.Log); n > vpnLogLines {
		v.st.Log = v.st.Log[n-vpnLogLines:]
	}
}

// exited records why openvpn ended.
func (v *vpnManager) exited(err error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	msg := v.st.Error
	var ee *exec.ExitError
	switch {
	case v.st.State == "stopping":
		msg = ""
	case msg != "":
	case errors.As(err, &ee) && len(v.st.Log) == 0 && (ee.ExitCode() == 126 || ee.ExitCode() == 127):
		msg = "the password prompt was cancelled or not authorized"
	case err != nil:
		msg = "openvpn stopped (" + err.Error() + "); see the log"
	default:
		msg = "openvpn stopped; see the log"
	}
	v.st = vpnStatus{State: "off", Profile: v.st.Profile, Error: msg, Log: v.st.Log}
	v.cmd, v.conn = nil, nil
}

// manage attaches to the management socket, which appears once the user has
// approved the password dialog, and follows openvpn until it exits.
func (v *vpnManager) manage(sock string, done chan struct{}) {
	var conn net.Conn
	for {
		c, err := net.Dial("unix", sock)
		if err == nil {
			conn = c
			break
		}
		select {
		case <-done:
			return
		case <-time.After(200 * time.Millisecond):
		}
	}
	defer conn.Close()

	v.mu.Lock()
	stopping := v.st.State == "stopping"
	v.conn = conn
	if stopping {
		io.WriteString(conn, "signal SIGTERM\n")
	} else {
		if v.st.State == "starting" {
			v.st.State = "connecting"
		}
		io.WriteString(conn, "state on all\n")
	}
	v.mu.Unlock()

	sc := bufio.NewScanner(conn)
	for sc.Scan() {
		v.event(sc.Text())
	}
}

// event applies one management-interface line.
func (v *vpnManager) event(line string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.st.State == "stopping" {
		return
	}
	if rest, ok := strings.CutPrefix(line, ">PASSWORD:"); ok {
		parts := strings.Split(rest, "'")
		if strings.HasPrefix(rest, "Need ") && len(parts) >= 3 {
			v.st.State, v.st.Need = "auth", parts[1]
			v.st.NeedUsr = strings.Contains(parts[2], "username")
		} else if strings.HasPrefix(rest, "Verification Failed") {
			v.st.Error = "the VPN server rejected those credentials"
		}
		return
	}
	// time,STATE,description,tunnel IP,remote IP,… (history lines lack the prefix)
	f := strings.Split(strings.TrimPrefix(line, ">STATE:"), ",")
	if len(f) < 5 || v.st.Need != "" {
		return
	}
	switch f[1] {
	case "CONNECTED":
		v.st.State, v.st.IP, v.st.Remote, v.st.Error = "connected", f[3], f[4], ""
		if f[2] != "SUCCESS" {
			v.st.Error = "connected with problems (" + f[2] + "); see the log"
		}
	case "EXITING":
	case "CONNECTING", "RECONNECTING", "WAIT", "AUTH", "GET_CONFIG", "ASSIGN_IP", "ADD_ROUTES", "RESOLVE", "TCP_CONNECT":
		v.st.State, v.st.IP = "connecting", ""
	}
}

// answer sends the credentials openvpn is waiting for. They go straight down the
// socket and are never stored.
func (v *vpnManager) answer(username, password string) error {
	if strings.ContainsAny(username+password, "\r\n") {
		return errors.New("credentials can't contain line breaks")
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.st.State != "auth" || v.conn == nil {
		return errors.New("the VPN isn't asking for credentials")
	}
	q := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	realm := q.Replace(v.st.Need)
	msg := fmt.Sprintf("password \"%s\" \"%s\"\n", realm, q.Replace(password))
	if v.st.NeedUsr {
		msg = fmt.Sprintf("username \"%s\" \"%s\"\n", realm, q.Replace(username)) + msg
	}
	if _, err := io.WriteString(v.conn, msg); err != nil {
		return err
	}
	v.st.State, v.st.Need, v.st.NeedUsr, v.st.Error = "connecting", "", false, ""
	return nil
}

// disconnect asks openvpn to exit cleanly (removing its routes) and waits up to
// timeout for it to do so.
func (v *vpnManager) disconnect(timeout time.Duration) {
	v.mu.Lock()
	if v.st.State == "off" {
		v.mu.Unlock()
		return
	}
	v.st.State, v.st.IP, v.st.Need = "stopping", "", ""
	done := v.done
	if v.conn != nil {
		io.WriteString(v.conn, "signal SIGTERM\n")
	} else if v.cmd != nil {
		// Still at the password dialog: this dismisses it. If openvpn has just
		// become root the kill is refused and manage() sends SIGTERM instead.
		v.cmd.Process.Kill()
	}
	v.mu.Unlock()
	select {
	case <-done:
	case <-time.After(timeout):
	}
}

// vpnTunnels lists the tun/tap interfaces that are up, whoever created them.
func vpnTunnels() []map[string]string {
	out := []map[string]string{}
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || !(strings.HasPrefix(i.Name, "tun") || strings.HasPrefix(i.Name, "tap")) {
			continue
		}
		ip := ""
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil {
				ip = n.IP.String()
				break
			}
		}
		out = append(out, map[string]string{"name": i.Name, "ip": ip})
	}
	return out
}

func importVPNProfile(name, content string) error {
	name = filepath.Base(strings.ReplaceAll(strings.TrimSpace(name), `\`, "/"))
	if !strings.EqualFold(filepath.Ext(name), ".ovpn") || strings.HasPrefix(name, ".") {
		return errors.New("choose a .ovpn file")
	}
	if err := checkVPNProfile([]byte(content)); err != nil {
		return err
	}
	dir := vpnImportDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	// O_EXCL: never overwrite. 0600: profiles carry private keys.
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return errors.New("a profile with that name is already imported; remove it first")
	} else if err != nil {
		return err
	}
	_, err = f.WriteString(content)
	return errors.Join(err, f.Close())
}

// handleVPN serves GET (state, profiles, tunnels) and POST (one operation, then
// the same reply).
func handleVPN(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if r.Method == http.MethodPost {
		var req struct {
			Op       string `json:"op"`
			Path     string `json:"path"`
			Name     string `json:"name"`
			Content  string `json:"content"`
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2*vpnMaxProfile)).Decode(&req); err != nil {
			http.Error(w, "bad request, or profile too large", http.StatusBadRequest)
			return
		}
		var err error
		switch req.Op {
		case "connect", "delete":
			p, ok := findVPNProfile(req.Path)
			switch {
			case !ok:
				err = errors.New("no such profile")
			case req.Op == "connect":
				err = vpn.connect(p)
			case !p.Imported:
				err = errors.New("only imported profiles can be removed here")
			default:
				err = os.Remove(p.Path)
			}
		case "disconnect":
			vpn.disconnect(5 * time.Second)
		case "auth":
			err = vpn.answer(req.Username, req.Password)
		case "import":
			err = importVPNProfile(req.Name, req.Content)
		default:
			err = errors.New("unknown op")
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(map[string]any{
		"status": vpn.status(), "profiles": listVPNProfiles(), "tunnels": vpnTunnels(),
	})
}
