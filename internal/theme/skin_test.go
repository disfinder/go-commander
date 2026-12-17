// Part of go-commander.
// SPDX-License-Identifier: GPL-3.0-or-later

package theme

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/disfinder/go-commander/internal/tty"
)

// testSkin is a skin file in the format of Midnight Commander, written for
// this test. Its colours are chosen to tell the fields apart, not to look good.
const testSkin = `
# a skin for testing
[skin]
    description = Test skin

[aliases]
    paper = lightgray
    ink = main
    main = black
    loud = bold+underline

[core]
    _default_ = ink;paper
    selected = white;blue
    marked = red;;loud
    markselect = brightred;blue
    header = ;;bold
    reverse = paper;ink
    input = black;cyan
    inputunchanged = gray;cyan
    gauge = green;black

[dialog]
    _default_ = white;magenta
    dfocus = black;white
    dhotnormal = yellow
    dtitle = ;;bold

[error]
    _default_ = white;red
    errdfocus = red;white
    errdhotnormal = yellow;;bold+italic
    errdtitle = brightcyan

[statusbar]
    _default_ = black;cyan

[buttonbar]
    hotkey = white;black
    button = black;green

[filehighlight]
    directory = blue
    executable = green;;bold
    symlink = cyan
    stalelink = brightred;;blink
    device = magenta

[Lines]
    horiz = =
    vert = !
    lefttop = 1
    righttop = 2
    leftbottom = 3
    rightbottom = 4
`

var (
	black, red, green, blue  = tty.Palette(0), tty.Palette(1), tty.Palette(2), tty.Palette(4)
	magenta, cyan, lightgray = tty.Palette(5), tty.Palette(6), tty.Palette(7)
	gray, brightred, yellow  = tty.Palette(8), tty.Palette(9), tty.Palette(11)
	brightcyan, white        = tty.Palette(14), tty.Palette(15)
	bold, underline          = tty.AttrBold, tty.AttrUnderline
)

func mustSkin(t *testing.T, text string) *Theme {
	t.Helper()
	th, err := FromSkin([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return th
}

func TestFromSkin(t *testing.T) {
	th := mustSkin(t, testSkin)
	normal := tty.Style{Fg: black, Bg: lightgray}

	checks := []struct {
		name      string
		got, want tty.Style
	}{
		// What a pair leaves out comes from the default pair.
		{"text", th.Text, normal},
		{"header", th.Header, tty.Style{Fg: black, Bg: lightgray, Attrs: bold}},
		{"marked", th.Marked, tty.Style{Fg: red, Bg: lightgray, Attrs: bold | underline}},
		{"frame", th.Frame, normal},
		{"frame of the active panel", th.FrameActive, normal},
		{"title", th.Title, normal},
		{"title of the active panel", th.TitleActive, tty.Style{Fg: lightgray, Bg: black}},
		{"status line", th.Status, tty.Style{Fg: black, Bg: cyan}},
		{"hint key", th.HintKey, tty.Style{Fg: white, Bg: black}},
		{"hint label", th.HintLabel, tty.Style{Fg: black, Bg: green}},

		{"plain file", th.Kinds[File], normal},
		{"directory", th.Kinds[Dir], tty.Style{Fg: blue, Bg: lightgray}},
		{"program", th.Kinds[Exec], tty.Style{Fg: green, Bg: lightgray, Attrs: bold}},
		{"link", th.Kinds[Link], tty.Style{Fg: cyan, Bg: lightgray}},
		{"broken link", th.Kinds[BrokenLink], tty.Style{Fg: brightred, Bg: lightgray, Attrs: tty.AttrBlink}},
		{"special file", th.Kinds[Special], tty.Style{Fg: magenta, Bg: lightgray}},

		// A section's own default pair comes before the general one.
		{"dialog text", th.Dialog.Text, tty.Style{Fg: white, Bg: magenta}},
		{"dialog frame", th.Dialog.Frame, tty.Style{Fg: white, Bg: magenta}},
		{"dialog title", th.Dialog.Title, tty.Style{Fg: white, Bg: magenta, Attrs: bold}},
		{"dialog button", th.Dialog.Button, tty.Style{Fg: white, Bg: magenta}},
		{"dialog button with focus", th.Dialog.ButtonFocus, tty.Style{Fg: black, Bg: white}},
		{"dialog button letter", th.Dialog.ButtonKey, tty.Style{Fg: yellow, Bg: magenta}},
		{"dialog input", th.Dialog.Input, tty.Style{Fg: black, Bg: cyan}},
		{"dialog input, untouched", th.Dialog.InputFresh, tty.Style{Fg: gray, Bg: cyan}},
		{"dialog gauge", th.Dialog.Gauge, tty.Style{Fg: green, Bg: black}},

		{"alert text", th.Alert.Text, tty.Style{Fg: white, Bg: red}},
		{"alert title", th.Alert.Title, tty.Style{Fg: brightcyan, Bg: red}},
		{"alert button with focus", th.Alert.ButtonFocus, tty.Style{Fg: red, Bg: white}},
		{"alert button letter", th.Alert.ButtonKey, tty.Style{Fg: yellow, Bg: red, Attrs: bold | tty.AttrItalic}},
		{"alert input", th.Alert.Input, tty.Style{Fg: black, Bg: cyan}},

		// The cursor takes the colours of the skin whole, not the file's.
		{"cursor on a directory", th.RowStyle(Dir, false, true, true), tty.Style{Fg: white, Bg: blue}},
		{"cursor on a marked file", th.RowStyle(File, true, true, true), tty.Style{Fg: brightred, Bg: blue}},
		// The panel without the focus shows no cursor.
		{"cursor without focus", th.RowStyle(Dir, false, true, false), th.RowStyle(Dir, false, false, false)},
		{"cursor without focus on a marked file", th.RowStyle(File, true, true, false), th.Marked},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, c.got, c.want)
		}
	}

	if th.Name != "Test skin" {
		t.Errorf("name = %q", th.Name)
	}
	b := th.Border
	if b.Horizontal != '=' || b.Vertical != '!' || b.TopLeft != '1' || b.TopRight != '2' || b.BottomLeft != '3' || b.BottomRight != '4' {
		t.Errorf("border = %q", []rune{b.Horizontal, b.Vertical, b.TopLeft, b.TopRight, b.BottomLeft, b.BottomRight})
	}
	// A skin without double lines draws dialogs with its single ones.
	if th.DialogBorder != th.Border {
		t.Errorf("dialog border = %+v", th.DialogBorder)
	}
	if th.GaugeDone == 0 || th.GaugeRest == 0 {
		t.Errorf("a skin has no say about the gauge characters; they must stay")
	}
}

func TestFromSkinColours(t *testing.T) {
	tests := []struct {
		value string
		want  tty.Style
	}{
		{"red;blue", tty.Style{Fg: red, Bg: blue}},
		{"brown;", tty.Style{Fg: tty.Palette(3), Bg: lightgray}},
		{"brightgreen;brightblue", tty.Style{Fg: tty.Palette(10), Bg: tty.Palette(12)}},
		{"brightmagenta;white", tty.Style{Fg: tty.Palette(13), Bg: white}},
		{"default;default", tty.Style{}},
		{"red;default", tty.Style{Fg: red}},
		{"color0;color255", tty.Style{Fg: tty.Palette(0), Bg: tty.Palette(255)}},
		{"color123", tty.Style{Fg: tty.Palette(123), Bg: lightgray}},
		{"rgb000;rgb555", tty.Style{Fg: tty.Palette(16), Bg: tty.Palette(231)}},
		{"rgb123", tty.Style{Fg: tty.Palette(16 + 36 + 12 + 3), Bg: lightgray}},
		{"gray0;gray23", tty.Style{Fg: tty.Palette(232), Bg: tty.Palette(255)}},
		{"#1a2B3c;#abc", tty.Style{Fg: tty.RGB(0x1a, 0x2b, 0x3c), Bg: tty.RGB(0xaa, 0xbb, 0xcc)}},
		{"RED;Blue;BOLD", tty.Style{Fg: red, Bg: blue, Attrs: bold}},
		{" red ; blue ; bold + italic ", tty.Style{Fg: red, Bg: blue, Attrs: bold | tty.AttrItalic}},
		{";;underline+reverse+blink", tty.Style{Fg: black, Bg: lightgray, Attrs: underline | tty.AttrReverse | tty.AttrBlink}},
		{";;none", tty.Style{Fg: black, Bg: lightgray}},
		{"", tty.Style{Fg: black, Bg: lightgray}},
		{"red;blue;bold;", tty.Style{Fg: red, Bg: blue, Attrs: bold}},
	}
	for _, tt := range tests {
		th := mustSkin(t, "[core]\n_default_ = black;lightgray\nselected = "+tt.value+"\n")
		if got := th.Cursor.Style; got != tt.want {
			t.Errorf("selected = %q gives %+v, want %+v", tt.value, got, tt.want)
		}
	}
}

func TestFromSkinInheritsAttributes(t *testing.T) {
	th := mustSkin(t, "[core]\n_default_ = black;lightgray;bold\nmarked = red\nheader = ;;none\n[dialog]\ndfocus = ;blue\n")
	if want := (tty.Style{Fg: red, Bg: lightgray, Attrs: bold}); th.Marked != want {
		t.Errorf("a pair without attributes takes those of the default pair: %+v", th.Marked)
	}
	if want := (tty.Style{Fg: black, Bg: lightgray}); th.Header != want {
		t.Errorf("none takes all attributes off: %+v", th.Header)
	}
	// A section without a default pair of its own uses the general one.
	if want := (tty.Style{Fg: black, Bg: blue, Attrs: bold}); th.Dialog.ButtonFocus != want {
		t.Errorf("dialog focus = %+v", th.Dialog.ButtonFocus)
	}
}

func TestFromSkinWithoutAnythingIsUsable(t *testing.T) {
	th := mustSkin(t, "[skin]\ndescription = empty\n")
	def := Default()
	// Lines and gauge come from the built-in theme; colours are the
	// terminal's own.
	if th.Border != def.Border || th.DialogBorder != def.DialogBorder || th.GaugeDone != def.GaugeDone {
		t.Errorf("an empty skin must leave the built-in lines alone")
	}
	if th.Text != (tty.Style{}) {
		t.Errorf("text = %+v", th.Text)
	}
}

func TestFromSkinLines(t *testing.T) {
	th := mustSkin(t, `
[Lines]
horiz = ─
vert = │
lefttop = ┌
righttop = ┐
leftbottom = └
rightbottom = ┘
leftmiddle = ├
rightmiddle = ┤
topmiddle = ┬
bottommiddle = ┴
cross = ┼
dhoriz = ═
dvert = ║
dlefttop = ╔
drighttop = ╗
dleftbottom = ╚
drightbottom = ╝
`)
	if th.Border != tty.BorderLight {
		t.Errorf("border = %+v, want the light lines", th.Border)
	}
	d := th.DialogBorder
	if d.Horizontal != '═' || d.Vertical != '║' || d.TopLeft != '╔' || d.TopRight != '╗' || d.BottomLeft != '╚' || d.BottomRight != '╝' {
		t.Errorf("dialog border = %+v, want the double lines", d)
	}

	// The names the manual gives for the joints work as well.
	th = mustSkin(t, "[Lines]\ncentertop = T\ncenterbottom = B\ncentermiddle = X\n")
	if th.Border.TeeTop != 'T' || th.Border.TeeBottom != 'B' || th.Border.Cross != 'X' {
		t.Errorf("joints = %q %q %q", th.Border.TeeTop, th.Border.TeeBottom, th.Border.Cross)
	}
	// A line character that is given as nothing, or as more than one
	// character, is left as it was.
	th = mustSkin(t, "[Lines]\nhoriz =\nvert = ab\n")
	if th.Border.Horizontal != Default().Border.Horizontal || th.Border.Vertical != Default().Border.Vertical {
		t.Errorf("a bad line character replaced the built-in one")
	}
}

func TestFromSkinErrors(t *testing.T) {
	tests := []struct {
		name, text, want string
	}{
		{"not a key file", "selected = black", "line 1"},
		{"unknown colour", "[core]\nselected = blak;cyan\n", `[core] selected: unknown colour "blak"`},
		{"unknown attribute", "[core]\nselected = black;cyan;shiny\n", `[core] selected: unknown attribute "shiny"`},
		{"colour number too big", "[core]\nselected = color256\n", `unknown colour "color256"`},
		{"cube digit too big", "[core]\nselected = rgb006\n", `unknown colour "rgb006"`},
		{"grey too big", "[core]\nselected = gray24\n", `unknown colour "gray24"`},
		{"bad hexadecimal colour", "[core]\nselected = #12345\n", `unknown colour "#12345"`},
		{"too many fields", "[core]\nselected = a;b;c;d\n", "[core] selected"},
		{"alias loop", "[aliases]\na = b\nb = a\n[core]\nselected = a\n", "alias"},
		{"bad colour in a section default", "[dialog]\n_default_ = nope\n", `[dialog] _default_: unknown colour "nope"`},
	}
	for _, tt := range tests {
		_, err := FromSkin([]byte(tt.text))
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: error %v, want one that says %q", tt.name, err, tt.want)
		}
	}
}

// Skins that people have must load. This test reads the skins of a Midnight
// Commander that is installed on this machine; without one it is skipped.
func TestFromSkinReadsInstalledSkins(t *testing.T) {
	var files []string
	for _, dir := range []string{
		"/usr/share/mc/skins", "/usr/local/share/mc/skins", "/opt/homebrew/share/mc/skins", "/opt/local/share/mc/skins",
	} {
		found, _ := filepath.Glob(filepath.Join(dir, "*.ini"))
		files = append(files, found...)
	}
	if len(files) == 0 {
		t.Skip("no Midnight Commander skins are installed here")
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Errorf("%s: %v", file, err)
			continue
		}
		th, err := FromSkin(data)
		if err != nil {
			t.Errorf("%s: %v", filepath.Base(file), err)
			continue
		}
		// Whatever the skin, the cursor must show.
		if th.RowStyle(File, false, true, true) == th.RowStyle(File, false, false, true) {
			t.Errorf("%s: the cursor row looks like any other row", filepath.Base(file))
		}
		if th.Border.Horizontal == 0 || th.Border.TopLeft == 0 || th.DialogBorder.Vertical == 0 {
			t.Errorf("%s: line characters are missing", filepath.Base(file))
		}
	}
	t.Logf("%d installed skins read", len(files))
}

// No file, however broken, may do worse than be refused.
func FuzzFromSkin(f *testing.F) {
	f.Add(testSkin)
	f.Add("[aliases]\na = b\nb = c\nc = a\n[core]\n_default_ = a;b;c\n")
	f.Add("[Lines]\nhoriz = \xff\nvert = 世\n[core]\nselected = #fff;rgb555;bold+none\n")
	f.Fuzz(func(t *testing.T, text string) {
		th, err := FromSkin([]byte(text))
		if err != nil {
			return
		}
		for _, k := range allKinds {
			th.RowStyle(k, true, true, true)
		}
		b := th.Border
		for _, r := range []rune{b.Horizontal, b.Vertical, b.TopLeft, b.TopRight, b.BottomLeft, b.BottomRight} {
			if r == 0 {
				t.Fatalf("a skin left a frame without a line character: %+v", b)
			}
		}
	})
}
