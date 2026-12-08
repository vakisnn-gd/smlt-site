package main

import (
	"bytes"
	"crypto/rand"
	"image"
	"image/color"
	"image/png"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

var (
	captchas   = make(map[string]*Captcha)
	nonces     = make(map[string]time.Time)
	rateLimits = make(map[string]*RateLimit)
	mu         sync.Mutex
)

func randInt(max int) int {
	n, _ := rand.Int(rand.Reader, big.NewInt(int64(max)))
	return int(n.Int64())
}

func randWord() string {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	const length = 6
	answer := make([]byte, length)
	for i := range answer {
		answer[i] = alphabet[randInt(len(alphabet))]
	}
	return string(answer)
}

func createCaptcha() *Captcha {
	id := uuid.New().String()
	answer := randWord()

	mu.Lock()
	captchas[id] = &Captcha{ID: id, Answer: answer, CreatedAt: time.Now()}
	mu.Unlock()

	return &Captcha{ID: id, Answer: answer, CreatedAt: time.Now()}
}

const (
	captchaTTL = 5 * time.Minute
	nonceTTL   = 10 * time.Minute
)

func consumeCaptcha(id string, nonceVal string) (*Captcha, bool) {
	mu.Lock()
	defer mu.Unlock()

	c, ok := captchas[id]
	if !ok || time.Since(c.CreatedAt) > captchaTTL {
		return nil, false
	}

	nonceCreated, known := nonces[nonceVal]
	if !known || time.Since(nonceCreated) > nonceTTL {
		return nil, false
	}

	delete(captchas, id)
	delete(nonces, nonceVal)
	return c, true
}

func captchaAnswer(id string) (string, bool) {
	mu.Lock()
	defer mu.Unlock()
	c, ok := captchas[id]
	if !ok || time.Since(c.CreatedAt) > captchaTTL {
		return "", false
	}
	return c.Answer, true
}

func drawCaptchaImage(answer string) []byte {
	width := 220
	height := 70

	bg := color.RGBA{R: 240, G: 240, B: 245, A: 255}
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, bg)
		}
	}

	for i := 0; i < 1500; i++ {
		x := randInt(width)
		y := randInt(height)
		c := color.RGBA{
			R: uint8(150 + randInt(105)),
			G: uint8(150 + randInt(105)),
			B: uint8(150 + randInt(105)),
			A: 255,
		}
		img.Set(x, y, c)
	}

	for i := 0; i < 6; i++ {
		x1 := randInt(width)
		y1 := randInt(height)
		x2 := randInt(width)
		y2 := randInt(height)
		lineColor := color.RGBA{
			R: uint8(100 + randInt(155)),
			G: uint8(100 + randInt(155)),
			B: uint8(100 + randInt(155)),
			A: 255,
		}
		drawLine(img, x1, y1, x2, y2, lineColor)
	}

	letterColors := []color.RGBA{
		{R: 30, G: 60, B: 150, A: 255},
		{R: 150, G: 30, B: 60, A: 255},
		{R: 30, G: 120, B: 60, A: 255},
		{R: 130, G: 70, B: 20, A: 255},
		{R: 90, G: 30, B: 130, A: 255},
	}

	face := basicfont.Face7x13
	totalWidth := len(answer) * 22
	startX := (width - totalWidth) / 2
	baseY := height/2 + 5

	for i, ch := range strings.ToUpper(answer) {
		dx := startX + i*22 + randInt(4) - 2
		dy := baseY + randInt(8) - 4
		c := letterColors[randInt(len(letterColors))]
		drawChar(img, dx, dy, ch, face, c)
	}

	for i := 0; i < 4; i++ {
		x1 := randInt(width)
		y1 := randInt(height)
		x2 := randInt(width)
		y2 := randInt(height)
		arcColor := color.RGBA{
			R: uint8(80 + randInt(150)),
			G: uint8(80 + randInt(150)),
			B: uint8(80 + randInt(150)),
			A: 255,
		}
		drawCurve(img, x1, y1, x2, y2, arcColor)
	}

	var buf bytes.Buffer
	png.Encode(&buf, img)
	return buf.Bytes()
}

func drawChar(img *image.RGBA, x, y int, ch rune, face font.Face, c color.Color) {
	dr, mask, maskp, advance, ok := face.Glyph(fixed.P(x, y), ch)
	if !ok {
		return
	}
	dr = dr.Intersect(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
	if dr.Empty() {
		return
	}
	for dy := 0; dy < dr.Dy(); dy++ {
		for dx := 0; dx < dr.Dx(); dx++ {
			_, _, _, alpha := mask.At(maskp.X+dx, maskp.Y+dy).RGBA()
			if alpha > 0 {
				img.Set(dr.Min.X+dx, dr.Min.Y+dy, c)
			}
		}
	}
	_ = advance
}

func drawLine(img *image.RGBA, x1, y1, x2, y2 int, c color.Color) {
	dx := abs(x2 - x1)
	dy := abs(y2 - y1)
	sx := -1
	if x1 < x2 {
		sx = 1
	}
	sy := -1
	if y1 < y2 {
		sy = 1
	}
	err := dx - dy
	for {
		if x1 >= 0 && x1 < img.Bounds().Dx() && y1 >= 0 && y1 < img.Bounds().Dy() {
			img.Set(x1, y1, c)
		}
		if x1 == x2 && y1 == y2 {
			break
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x1 += sx
		}
		if e2 < dx {
			err += dx
			y1 += sy
		}
	}
}

func drawCurve(img *image.RGBA, x1, y1, x2, y2 int, c color.Color) {
	midx := (x1 + x2) / 2
	midy := (y1+y2)/2 - 15
	for t := 0.0; t <= 1.0; t += 0.01 {
		px := int((1-t)*(1-t)*float64(x1) + 2*(1-t)*t*float64(midx) + t*t*float64(x2))
		py := int((1-t)*(1-t)*float64(y1) + 2*(1-t)*t*float64(midy) + t*t*float64(y2))
		if px >= 0 && px < img.Bounds().Dx() && py >= 0 && py < img.Bounds().Dy() {
			img.Set(px, py, c)
		}
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func handleCaptchaImage(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/captcha/image/")
	id = sanitizeInput(id)

	answer, ok := captchaAnswer(id)
	if !ok {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	pngData := drawCaptchaImage(answer)

	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Expires", "0")
	w.Write(pngData)
}

func cleanupExpired() {
	for {
		time.Sleep(time.Minute)
		mu.Lock()
		for id, c := range captchas {
			if time.Since(c.CreatedAt) > captchaTTL {
				delete(captchas, id)
			}
		}
		now := time.Now()
		for n, created := range nonces {
			if now.Sub(created) > nonceTTL {
				delete(nonces, n)
			}
		}
		for ip, rl := range rateLimits {
			if time.Since(rl.LastTry) > 30*time.Minute {
				delete(rateLimits, ip)
			}
		}
		mu.Unlock()
		pruneExpiredTokens()
	}
}

func checkRateLimit(key string, maxAttempts int, window, lockout time.Duration) bool {
	mu.Lock()
	defer mu.Unlock()

	now := time.Now()
	rl, exists := rateLimits[key]
	if !exists {
		rateLimits[key] = &RateLimit{Attempts: 1, LastTry: now}
		return true
	}

	if now.Before(rl.LockedUntil) {
		return false
	}
	if now.Sub(rl.LastTry) > window {
		rl.Attempts = 0
	}
	rl.Attempts++
	rl.LastTry = now
	if rl.Attempts > maxAttempts {
		rl.LockedUntil = now.Add(lockout)
		return false
	}
	return true
}
