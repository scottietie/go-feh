package main

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

// CONFIGURATION
const (
	ReloadInterval = 1000 * time.Millisecond
)

// App represents the state of our application
type App struct {
	img       *ebiten.Image
	imgWidth  int
	imgHeight int

	// Dragging state
	isDragging bool
	dragStartX int
	dragStartY int
}

// Thread-safe storage for the latest image
var (
	latestImg image.Image
	imgMutex  sync.Mutex
)

func (a *App) Update() error {
	// 1. ESCAPE TO QUIT
	if ebiten.IsKeyPressed(ebiten.KeyEscape) {
		return ebiten.Termination
	}

	// 2. CHECK FOR NEW IMAGE FROM FETCH ROUTINE
	imgMutex.Lock()
	if latestImg != nil {
		a.img = ebiten.NewImageFromImage(latestImg)
		bounds := latestImg.Bounds()
		a.imgWidth, a.imgHeight = bounds.Dx(), bounds.Dy()

		// Resize window to match image exactly
		ebiten.SetWindowSize(a.imgWidth, a.imgHeight)

		latestImg = nil // Clear so we don't re-process untill next update
	}
	imgMutex.Unlock()

	// 3. DRAGGABLE WINDOW LOGIC
	cx, cy := ebiten.CursorPosition()

	if ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
		if !a.isDragging {
			a.isDragging = true
			a.dragStartX, a.dragStartY = cx, cy
		} else {
			wx, wy := ebiten.WindowPosition()
			dx := cx - a.dragStartX
			dy := cy - a.dragStartY
			ebiten.SetWindowPosition(wx+dx, wy+dy)
		}
	} else {
		a.isDragging = false
	}

	return nil
}

func (a *App) Draw(screen *ebiten.Image) {
	if a.img != nil {
		screen.DrawImage(a.img, nil)
	}
}

func (a *App) Layout(outsideWidth, outsideHeight int) (int, int) {
	if a.imgWidth == 0 {
		return 800, 600
	}
	return a.imgWidth, a.imgHeight
}

// Helper to load image data from either HTTP or Local File
func fetchImageData(source string, client *http.Client) ([]byte, error) {
	// CASE A: HTTP/HTTPS URL
	if strings.HasPrefix(source, "http://") || strings.HasPrefix(source, "https://") {
		resp, err := client.Get(source)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		return io.ReadAll(resp.Body)
	}

	// CASE B: Local File
	// Check if file exists first to avoid unnecessary errors
	if _, err := os.Stat(source); os.IsNotExist(err) {
		return nil, fmt.Errorf("file not found")
	}
	return os.ReadFile(source)
}

// BACKGROUND WORKER
func startImageFetcher(source string) {
	client := &http.Client{Timeout: 800 * time.Millisecond}

	for {
		data, err := fetchImageData(source, client)
		if err != nil {
			log.Printf("Source error (%s): %v\n", source, err)
			time.Sleep(ReloadInterval)
			continue
		}

		// Decode standard Go image
		img, _, err := image.Decode(bytes.NewReader(data))
		if err == nil {
			imgMutex.Lock()
			latestImg = img
			imgMutex.Unlock()
		} else {
			log.Println("Decode error:", err)
		}

		time.Sleep(ReloadInterval)
	}
}

func main() {
	// 1. PARSE ARGUMENTS
	if len(os.Args) < 2 {
		fmt.Println("Usage: go run main.go <url_or_filepath>")
		fmt.Println("Example: go run main.go http://localhost:3000/image.jpg")
		fmt.Println("Example: go run main.go /tmp/screenshot.png")
		os.Exit(1)
	}
	source := os.Args[1]

	// 2. WINDOW SETUP
	ebiten.SetWindowDecorated(false) // Borderless
	ebiten.SetWindowFloating(true)   // Keep on top
	ebiten.SetWindowTitle("Go-Feh")
	
	// Start small, auto-resize will happen on first load
	ebiten.SetWindowSize(300, 300) 

	// 3. START BACKGROUND FETCHER
	go startImageFetcher(source)

	// 4. RUN LOOP
	if err := ebiten.RunGame(&App{}); err != nil {
		log.Fatal(err)
	}
}
