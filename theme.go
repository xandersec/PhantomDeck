package main

import (
	"fmt"
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// headerH is the number of terminal rows the title bar takes above the panels.
const headerH = 2

// sweetStops are the Ghostty "Sweet" theme's blue and purple, which the title,
// rule, and panel frames fade between.
var sweetStops = []string{"#7CB7FF", "#C74DED"}

// gradientAt returns the hex colour at t (0..1) along the stops.
func gradientAt(stops []string, t float64) string {
	seg := t * float64(len(stops)-1)
	i := int(seg)
	if i >= len(stops)-1 {
		i = len(stops) - 2
	}
	f := seg - float64(i)
	r1, g1, b1 := hexRGB(stops[i])
	r2, g2, b2 := hexRGB(stops[i+1])
	mix := func(a, b int) int {
		return int(math.Round(float64(a) + (float64(b)-float64(a))*f))
	}
	return fmt.Sprintf("#%02x%02x%02x", mix(r1, r2), mix(g1, g2), mix(b1, b2))
}

func hexRGB(h string) (r, g, b int) {
	fmt.Sscanf(h, "#%02x%02x%02x", &r, &g, &b)
	return r, g, b
}

// gradientText colours each rune of s along the gradient.
func gradientText(s string, bold bool) string {
	runes := []rune(s)
	var b strings.Builder
	for i, r := range runes {
		t := 0.0
		if len(runes) > 1 {
			t = float64(i) / float64(len(runes)-1)
		}
		st := lipgloss.NewStyle().Foreground(lipgloss.Color(gradientAt(sweetStops, t))).Bold(bold)
		b.WriteString(st.Render(string(r)))
	}
	return b.String()
}

// gradientBox draws a rounded frame of w×h around content, with the border
// fading from purple to blue across its width (top and bottom) and height
// (sides). Content lines are clipped or padded to fit.
func gradientBox(content string, w, h int) string {
	if w < 3 || h < 3 {
		return content
	}
	innerW, innerH := w-2, h-2
	lines := strings.Split(content, "\n")
	if len(lines) > innerH {
		lines = lines[:innerH]
	}
	for len(lines) < innerH {
		lines = append(lines, "")
	}

	edge := func(s string, t float64) string {
		return lipgloss.NewStyle().Foreground(lipgloss.Color(gradientAt(sweetStops, t))).Render(s)
	}
	fill := func(left, mid, right string) string {
		var b strings.Builder
		b.WriteString(edge(left, 0))
		for x := 0; x < innerW; x++ {
			b.WriteString(edge(mid, float64(x+1)/float64(w-1)))
		}
		b.WriteString(edge(right, 1))
		return b.String()
	}

	var out strings.Builder
	out.WriteString(fill("╭", "─", "╮"))
	for y, line := range lines {
		t := float64(y+1) / float64(h-1)
		row := lipgloss.NewStyle().Width(innerW).MaxWidth(innerW).Render(line)
		out.WriteString("\n" + edge("│", t) + row + edge("│", t))
	}
	out.WriteString("\n" + fill("╰", "─", "╯"))
	return out.String()
}

// header is the title bar: the gradient PhantomDeck name over a gradient rule.
func (m model) header() string {
	title := lipgloss.PlaceHorizontal(m.width, lipgloss.Center, gradientText("✦ PhantomDeck ✦", true))
	rule := gradientText(strings.Repeat("━", maxInt(1, m.width)), false)
	return title + "\n" + rule
}
