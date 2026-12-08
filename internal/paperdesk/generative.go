package paperdesk

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"strings"
	"time"
)

// A fixed, explicitly versioned generator; does not depend on math/rand
// implementation details or process-global state.
type editionRNG struct{ state uint64 }

func (r *editionRNG) next(n int) int {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	z ^= z >> 31
	return int(z % uint64(n))
}
func RenderGenerative(s Scene, now time.Time) (string, error) {
	if e := ValidateScene(s); e != nil {
		return "", e
	}
	if s.Kind != "generative" {
		return "", fmt.Errorf("generative page required")
	}
	date := s.ArtDate
	if date == "" {
		date = now.UTC().Format("2006-01-02")
	}
	hash := sha256.Sum256([]byte("paperdesk-edition-v1/" + date + "/" + s.ArtStyle + "/" + strings.ToUpper(s.Accent)))
	r := editionRNG{binary.BigEndian.Uint64(hash[:8])}
	var b strings.Builder
	officeStart(&b, s, "Original daily procedural composition. Seeded by UTC civil date, style and accent.")
	if s.ArtFrame != nil {
		beginSVGArtFrame(&b, artDisplayArea(s), s.ArtFrame, "24 24 752 386")
	} else {
		rect(&b, 22, 22, 756, 390, black)
		rect(&b, 24, 24, 752, 386, white)
	}
	b.WriteString(`<defs><clipPath id="edition"><rect x="24" y="24" width="752" height="386"/></clipPath></defs><g clip-path="url(#edition)">`)
	colors := []string{red, yellow, green, blue, black, white}
	if s.ArtStyle == "geometry" {
		// Modular asymmetrical print: broad blocks, concentric circles, triangular
		// forms and finely spaced line fields, seeded independently each day.
		rect(&b, 24, 24, 752, 386, white)
		for row := 0; row < 3; row++ {
			for col := 0; col < 6; col++ {
				x, y := 24+col*126, 24+row*129
				bg := colors[r.next(len(colors))]
				fg := colors[r.next(len(colors))]
				for fg == bg {
					fg = colors[r.next(len(colors))]
				}
				rect(&b, x, y, 126, 129, bg)
				switch r.next(5) {
				case 0:
					circle(&b, x+63, y+64, 53, fg)
					circle(&b, x+63, y+64, 25, bg)
				case 1:
					fmt.Fprintf(&b, `<path d="M%d %dL%d %dL%d %dZ" fill="%s"/>`, x, y+129, x+126, y+129, x+(r.next(2)*126), y, fg)
				case 2:
					for k := 0; k < 11; k++ {
						line(&b, x+10, y+10+k*10, x+116, y+10+k*10, 3, fg)
					}
				case 3:
					rect(&b, x+24, y+23, 78, 83, fg)
					rect(&b, x+39, y+38, 48, 53, bg)
				case 4:
					fmt.Fprintf(&b, `<path d="M%d %d A126 126 0 0 1 %d %d L%d %dZ" fill="%s"/>`, x, y, x+126, y+126, x, y+126, fg)
				}
			}
		}
		circle(&b, 400+r.next(70)-35, 217+r.next(50)-25, 46, s.Accent)
		circle(&b, 400, 217, 12, white)
	} else {
		rect(&b, 24, 24, 752, 386, white)
		sunX, sunY := 440+r.next(250), 96+r.next(54)
		circle(&b, sunX, sunY, 62, yellow)
		circle(&b, sunX, sunY, 45, s.Accent)
		for band := 0; band < 4; band++ {
			base := 230 + band*48
			ink := []string{blue, green, black, blue}[band]
			fmt.Fprintf(&b, `<path d="M24 %d`, base)
			for i := 0; i <= 16; i++ {
				x := 24 + i*47
				y := base - r.next(57)
				fmt.Fprintf(&b, "L%d %d", x, y)
			}
			fmt.Fprintf(&b, `L776 410H24Z" fill="%s"/>`, ink)
		}
		// Fine repeating grain suggests relief printing without simulating any real work.
		for i := 0; i < 95; i++ {
			x := 30 + r.next(740)
			y := 329 + r.next(76)
			l := 5 + r.next(38)
			line(&b, x, y, x+l, y+int(3*math.Sin(float64(x))), 1, white)
		}
		for i := 0; i < 21; i++ {
			x := 30 + r.next(740)
			y := 263 + r.next(43)
			h := 9 + r.next(30)
			line(&b, x, y, x+6, y-h, 2, black)
		}
	}
	b.WriteString("</g>")
	if s.ArtFrame != nil {
		endSVGArtFrame(&b)
	}
	if s.ShowHeader {
		officeText(&b, 24, 16, 10, black, "start", "Arial,sans-serif", "DAILY ART")
	}
	if s.ShowFooter {
		rect(&b, 24, 428, 6, 33, s.Accent)
		officeText(&b, 44, 450, 23, black, "start", "Georgia,serif", s.Title)
		label(&b, 776, 447, black, "end", "DAILY EDITION  /  "+date+" UTC")
	}
	b.WriteString("</svg>")
	return b.String(), nil
}
