package main

// passwordCatalog is the "Password Attacks" tab: online (network login) brute
// forcing and credential spraying, offline hash cracking, hash extraction from
// files and memory, and wordlist generation/mangling. It mirrors the CPTS
// Password Attacks workflow.
//
// Defaults point at the wordlists shipped on Kali: rockyou at
// /usr/share/wordlists/rockyou.txt and the full SecLists tree under
// /usr/share/seclists (install with `apt install seclists`). Every value is a
// placeholder you adjust, and the command box is editable for anything unusual.
//
// Use only against systems you are authorised to test.
var passwordCatalog = []Tool{

	// ── Online / network login ───────────────────────────────────────────────
	{
		Name: "hydra", Binary: "hydra", Category: "network login",
		Desc:             "Parallelised login brute-forcer across many services",
		PositionalsFirst: false,
		Flags: []Flag{
			{Flag: "-L", Name: "User list", Kind: KindString, Placeholder: "/usr/share/seclists/Usernames/top-usernames-shortlist.txt", Desc: "File of usernames"},
			{Flag: "-l", Name: "Single user", Kind: KindString, Placeholder: "administrator", Desc: "One username (use instead of -L)"},
			{Flag: "-P", Name: "Password list", Kind: KindString, Placeholder: "/usr/share/wordlists/rockyou.txt", Desc: "File of passwords"},
			{Flag: "-p", Name: "Single password", Kind: KindString, Placeholder: "Password1", Desc: "One password (spray; use instead of -P)"},
			{Flag: "-s", Name: "Port", Kind: KindInt, Placeholder: "22", Desc: "Non-default service port"},
			{Flag: "-t", Name: "Tasks", Kind: KindInt, Placeholder: "16", Desc: "Parallel tasks (lower for SSH: 4)"},
			{Flag: "-f", Name: "Stop on first", Kind: KindBool, Desc: "Exit after the first valid pair"},
			{Flag: "-V", Name: "Verbose", Kind: KindBool, Desc: "Show every attempt"},
			{Name: "Target", Kind: KindString, Positional: true, Required: true,
				Placeholder: "ssh://10.10.10.1", Desc: "service://host — e.g. ftp://, smb://, rdp://, or 'IP http-post-form \"...\"'"},
		},
	},
	{
		Name: "medusa", Binary: "medusa", Category: "network login",
		Desc: "Threaded, modular login brute-forcer (hydra alternative)",
		Flags: []Flag{
			{Flag: "-h", Name: "Host", Kind: KindString, Required: true, Placeholder: "10.10.10.1", Desc: "Target host (or -H hostfile)"},
			{Flag: "-u", Name: "Single user", Kind: KindString, Placeholder: "administrator", Desc: "One username"},
			{Flag: "-U", Name: "User list", Kind: KindString, Placeholder: "/usr/share/seclists/Usernames/top-usernames-shortlist.txt", Desc: "File of usernames"},
			{Flag: "-p", Name: "Single password", Kind: KindString, Placeholder: "Password1", Desc: "One password"},
			{Flag: "-P", Name: "Password list", Kind: KindString, Placeholder: "/usr/share/wordlists/rockyou.txt", Desc: "File of passwords"},
			{Flag: "-M", Name: "Module", Kind: KindChoice, Value: "ssh",
				Choices: []string{"ssh", "ftp", "smbnt", "http", "mysql", "mssql", "rdp", "vnc", "postgres", "telnet", "pop3", "imap"},
				Desc:    "Service module"},
			{Flag: "-n", Name: "Port", Kind: KindInt, Placeholder: "22", Desc: "Non-default port"},
			{Flag: "-t", Name: "Threads", Kind: KindInt, Placeholder: "8", Desc: "Concurrent logins"},
			{Flag: "-f", Name: "Stop on first", Kind: KindBool, Desc: "Stop after the first valid pair on a host"},
		},
	},

	// ── Credential spraying ──────────────────────────────────────────────────
	{
		Name: "netexec · password spray", Binary: "nxc smb", Category: "spraying",
		Desc:             "Spray one password across many users over SMB (watch lockout policy)",
		PositionalsFirst: true,
		Flags: []Flag{
			{Name: "Target", Kind: KindString, Positional: true, Required: true,
				Placeholder: "10.10.10.1 / 10.10.10.0/24", Desc: "Host, CIDR or file of targets"},
			{Flag: "-u", Name: "User list", Kind: KindString, Required: true, Placeholder: "users.txt", Desc: "File of usernames to spray"},
			{Flag: "-p", Name: "Password", Kind: KindString, Required: true, Placeholder: "Spring2024!", Desc: "The single password to try for everyone"},
			{Flag: "-d", Name: "Domain", Kind: KindString, Placeholder: "corp.local", Desc: "AD domain (omit with --local-auth)"},
			{Flag: "--local-auth", Name: "Local auth", Kind: KindBool, Desc: "Spray local accounts, not the domain"},
			{Flag: "--continue-on-success", Name: "Keep going", Kind: KindBool, Enabled: true, Desc: "Don't stop at the first hit"},
		},
	},
	{
		Name: "kerbrute · password spray", Binary: "kerbrute passwordspray", Category: "spraying",
		Desc: "Spray a password over Kerberos pre-auth — fast and quieter than SMB",
		Flags: []Flag{
			{Flag: "-d", Name: "Domain", Kind: KindString, Required: true, Placeholder: "corp.local", Desc: "Target AD domain"},
			{Flag: "--dc", Name: "DC", Kind: KindString, Placeholder: "10.10.10.1", Desc: "Domain controller (KDC); omit to use DNS"},
			{Flag: "--safe", Name: "Safe", Kind: KindBool, Desc: "Abort if any account is seen locked out"},
			{Name: "User list", Kind: KindString, Positional: true, Required: true, Placeholder: "users.txt", Desc: "File of usernames"},
			{Name: "Password", Kind: KindString, Positional: true, Required: true, Placeholder: "Password1", Desc: "The single password to spray"},
		},
	},

	// ── Offline hash cracking ────────────────────────────────────────────────
	{
		Name: "hashcat", Binary: "hashcat", Category: "hash cracking",
		Desc: "GPU hash cracker — dictionary, rules and mask attacks",
		Flags: []Flag{
			{Flag: "-m", Name: "Hash mode", Kind: KindString, Required: true, Placeholder: "1000", Desc: "Hash type (1000 NTLM, 1800 sha512crypt, 13100 Kerberoast, 18200 AS-REP)"},
			{Flag: "-a", Name: "Attack mode", Kind: KindChoice, Value: "0",
				Choices: []string{"0", "3", "6", "7", "1"},
				Desc:    "0 straight · 3 mask/brute · 6 hybrid wl+mask · 7 mask+wl · 1 combinator"},
			{Flag: "-r", Name: "Rules", Kind: KindString, Placeholder: "/usr/share/hashcat/rules/best64.rule", Desc: "Mangling rules (attack mode 0)"},
			{Flag: "-O", Name: "Optimized", Kind: KindBool, Enabled: true, Desc: "Optimized kernels (faster, max pw length)"},
			{Flag: "-w", Name: "Workload", Kind: KindString, Placeholder: "3", Desc: "Workload profile 1-4"},
			{Flag: "--username", Name: "Has usernames", Kind: KindBool, Desc: "Hash file is user:hash (strip the user)"},
			{Name: "Hash file", Kind: KindString, Positional: true, Required: true, Placeholder: "hashes.txt", Desc: "File of hashes to crack"},
			{Name: "Wordlist / mask", Kind: KindString, Positional: true, Placeholder: "/usr/share/wordlists/rockyou.txt", Desc: "Wordlist (mode 0) or mask like ?u?l?l?l?d?d (mode 3)"},
		},
	},
	{
		Name: "john", Binary: "john", Category: "hash cracking",
		Desc: "John the Ripper — auto-detects many formats; great for *2john output",
		Flags: []Flag{
			{Flag: "--wordlist", Name: "Wordlist", Kind: KindString, Joined: true, Placeholder: "/usr/share/wordlists/rockyou.txt", Desc: "Dictionary file (use --wordlist=PATH)"},
			{Flag: "--format", Name: "Format", Kind: KindString, Joined: true, Placeholder: "nt", Desc: "Force a format (nt, sha512crypt, krb5tgs, NetNTLMv2…)"},
			{Flag: "--rules", Name: "Rules", Kind: KindBool, Desc: "Apply default mangling rules"},
			{Flag: "--show", Name: "Show", Kind: KindBool, Desc: "Print already-cracked passwords"},
			{Name: "Hash file", Kind: KindString, Positional: true, Required: true, Placeholder: "hashes.txt", Desc: "File of hashes"},
		},
	},
	{
		Name: "hashid", Binary: "hashid", Category: "hash cracking",
		Desc: "Identify a hash type and show its hashcat/john mode",
		Flags: []Flag{
			{Flag: "-m", Name: "Hashcat mode", Kind: KindBool, Enabled: true, Desc: "Show the hashcat -m number"},
			{Flag: "-j", Name: "John format", Kind: KindBool, Desc: "Show the John --format name"},
			{Name: "Hash / file", Kind: KindString, Positional: true, Required: true, Placeholder: "'$1$...' or hashes.txt", Desc: "A hash string, or a file of hashes"},
		},
	},

	// ── Hash extraction ──────────────────────────────────────────────────────
	{
		Name: "*2john · extract hash", Binary: "{TOOL}", Category: "hash extraction",
		Desc: "Turn an encrypted file / key into a John-crackable hash — redirect to a file",
		Flags: []Flag{
			{Flag: "{TOOL}", Name: "Extractor", Kind: KindChoice, Value: "ssh2john",
				Choices: []string{"ssh2john", "zip2john", "rar2john", "keepass2john", "office2john", "pdf2john", "gpg2john"},
				Desc:    "Which *2john helper to run"},
			{Name: "Input file", Kind: KindString, Positional: true, Required: true, Placeholder: "id_rsa", Desc: "The protected file/key (pipe stdout to hash.txt, then crack with john)"},
		},
	},
	{
		Name: "unshadow", Binary: "unshadow", Category: "hash extraction",
		Desc: "Merge /etc/passwd and /etc/shadow into John-crackable hashes (redirect to a file)",
		Flags: []Flag{
			{Name: "passwd", Kind: KindString, Positional: true, Required: true, Placeholder: "passwd.txt", Desc: "The passwd file"},
			{Name: "shadow", Kind: KindString, Positional: true, Required: true, Placeholder: "shadow.txt", Desc: "The shadow file"},
		},
	},
	{
		Name: "pypykatz · parse LSASS", Binary: "pypykatz lsa minidump", Category: "hash extraction",
		Desc: "Offline-parse an lsass.dmp for NT hashes, Kerberos tickets and cleartext",
		Flags: []Flag{
			{Name: "Dump file", Kind: KindString, Positional: true, Required: true, Placeholder: "lsass.dmp", Desc: "LSASS minidump pulled from the target"},
		},
	},
	{
		Name: "mimikatz (victim)", Binary: "mimikatz.exe", Category: "windows creds",
		Desc: "Cheat-sheet line to run ON a Windows target (admin) — dump logon creds",
		Flags: []Flag{
			{Name: "Command", Kind: KindString, Positional: true, Required: true,
				Placeholder: "\"privilege::debug\" \"sekurlsa::logonpasswords\" exit", Desc: "mimikatz command chain (e.g. lsadump::sam, sekurlsa::ekeys)"},
		},
	},

	// ── Wordlists ────────────────────────────────────────────────────────────
	{
		Name: "cewl · site wordlist", Binary: "cewl", Category: "wordlists",
		Desc: "Crawl a target site and build a custom wordlist from its words",
		Flags: []Flag{
			{Flag: "-d", Name: "Depth", Kind: KindInt, Placeholder: "2", Desc: "Crawl depth"},
			{Flag: "-m", Name: "Min length", Kind: KindInt, Placeholder: "5", Desc: "Minimum word length"},
			{Flag: "-w", Name: "Output", Kind: KindString, Placeholder: "cewl.txt", Desc: "Write the wordlist to a file"},
			{Flag: "--with-numbers", Name: "With numbers", Kind: KindBool, Desc: "Include words with numbers"},
			{Name: "URL", Kind: KindString, Positional: true, Required: true, Placeholder: "http://10.10.10.1", Desc: "Site to crawl"},
		},
	},
	{
		Name: "crunch · generate", Binary: "crunch", Category: "wordlists", PositionalsFirst: true,
		Desc: "Generate a wordlist by length and character set / pattern",
		Flags: []Flag{
			{Flag: "-o", Name: "Output", Kind: KindString, Placeholder: "crunch.txt", Desc: "Write to a file (large lists!)"},
			{Flag: "-t", Name: "Pattern", Kind: KindString, Placeholder: "Pass@@@@", Desc: "Pattern (@ lower, , upper, %% digit, ^ symbol)"},
			{Name: "Min", Kind: KindString, Positional: true, Required: true, Placeholder: "8", Desc: "Minimum length"},
			{Name: "Max", Kind: KindString, Positional: true, Required: true, Placeholder: "8", Desc: "Maximum length"},
			{Name: "Charset", Kind: KindString, Positional: true, Placeholder: "abcdefgh1234", Desc: "Optional explicit character set"},
		},
	},
	{
		Name: "rsmangler · mutate list", Binary: "rsmangler", Category: "wordlists",
		Desc: "Expand a base wordlist with common mutations (append years, leet, case)",
		Flags: []Flag{
			{Flag: "--file", Name: "Input list", Kind: KindString, Required: true, Placeholder: "base.txt", Desc: "Base words to mangle (stdout → redirect to a file)"},
		},
	},
}
