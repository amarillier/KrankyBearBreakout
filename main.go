package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"math/rand"
	"net/url"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
	updatechecker "github.com/amarillier/go-update-checker"
	"github.com/gopxl/beep/v2"
	"github.com/gopxl/beep/v2/mp3"
	"github.com/gopxl/beep/v2/speaker"
)

//go:embed Resources/Sounds/wheeHoo.mp3
var soundWheeHooData []byte

//go:embed Resources/Sounds/uhOh.mp3
var soundUhOhData []byte

const (
	appVersion = "0.1.0"
	appAuthor  = "Allan Marillier"

	// Game constants
	windowWidth   = 800
	windowHeight  = 600
	paddleWidth   = 100
	paddleHeight  = 15
	paddleSpeed   = 8
	ballSize      = 10
	ballSpeed     = 5
	brickRows     = 5
	brickCols     = 10
	brickWidth    = 70
	brickHeight   = 25
	brickSpacing  = 5
	maxHighScores = 5
)

// Difficulty levels
type Difficulty int

const (
	DifficultyNormal Difficulty = iota
	DifficultyMedium
	DifficultyEasy
)

var difficultyLives = map[Difficulty]int{
	DifficultyNormal: 3,
	DifficultyMedium: 5,
	DifficultyEasy:   8,
}

// HighScore represents a high score entry with score, level, and lives remaining
type HighScore struct {
	Score int
	Level int
	Lives int // Lives remaining when game ended
}

var appName = "KrankyBear Breakout"
var appCopyright = "Copyright (c) Allan Marillier, 2025-" + strconv.Itoa(time.Now().Year())
var appGitHubUser = "amarillier"
var appGitHubRepo = "KrankyBearBreakout"
var appGitHubReleasesURL = "https://github.com/amarillier/KrankyBearBreakout/releases/latest"

// Custom widget for keyboard input
type keyboardWidget struct {
	widget.BaseWidget
	game   *Game
	window fyne.Window // Reference to window for boss key
}

func newKeyboardWidget(game *Game, window fyne.Window) *keyboardWidget {
	k := &keyboardWidget{game: game, window: window}
	k.ExtendBaseWidget(k)
	return k
}

func (k *keyboardWidget) TypedKey(ev *fyne.KeyEvent) {
	// Handle F12 boss key (function keys might not work as shortcuts on all platforms)
	if ev.Name == fyne.KeyF12 {
		// Pause the game if playing
		if k.game.state == StatePlaying {
			k.game.TogglePause()
		}
		// Hide the window
		if k.window != nil {
			k.window.Hide()
		}
		return
	}

	if k.game.state == StatePlaying || k.game.state == StatePaused {
		if ev.Name == fyne.KeyLeft {
			k.game.keys[fyne.KeyLeft] = true
			k.game.keyLastPress[fyne.KeyLeft] = time.Now()
			k.game.useMouse = false // Switch to keyboard control
		} else if ev.Name == fyne.KeyRight {
			k.game.keys[fyne.KeyRight] = true
			k.game.keyLastPress[fyne.KeyRight] = time.Now()
			k.game.useMouse = false // Switch to keyboard control
		} else if ev.Name == fyne.KeySpace || ev.Name == fyne.KeyP {
			k.game.TogglePause()
		} else if ev.Name == fyne.KeyZ {
			// Cheat code: Press Z (without modifier) to add an extra life (with 100 point penalty)
			k.game.lives++
			if k.game.score >= 100 {
				k.game.score -= 100
			} else {
				k.game.score = 0 // Don't go negative
			}
		}
	}
	// Note: TypedKey fires on key press, but for continuous movement we rely on shortcuts
}

func (k *keyboardWidget) TypedKeyUp(ev *fyne.KeyEvent) {
	// Always clear keys on key up, regardless of game state
	// This is critical for preventing stuck keys
	if ev.Name == fyne.KeyLeft {
		k.game.keys[fyne.KeyLeft] = false
		// Re-enable mouse control when key is released (if mouse is being used)
		if k.game.mouseX >= 0 {
			k.game.useMouse = true
		}
	} else if ev.Name == fyne.KeyRight {
		k.game.keys[fyne.KeyRight] = false
		// Re-enable mouse control when key is released (if mouse is being used)
		if k.game.mouseX >= 0 {
			k.game.useMouse = true
		}
	}
}

func (k *keyboardWidget) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(widget.NewLabel(""))
}

func (k *keyboardWidget) MinSize() fyne.Size {
	return fyne.NewSize(1, 1)
}

func (k *keyboardWidget) FocusGained() {
	// Widget gained focus
}

func (k *keyboardWidget) FocusLost() {
	// Widget lost focus - clear keys
	k.game.keys[fyne.KeyLeft] = false
	k.game.keys[fyne.KeyRight] = false
}

func (k *keyboardWidget) TypedRune(r rune) {
	// Handle rune input if needed
}

// Mouse handling widget for paddle control
type mouseWidget struct {
	widget.BaseWidget
	game *Game
}

func newMouseWidget(game *Game) *mouseWidget {
	m := &mouseWidget{game: game}
	m.ExtendBaseWidget(m)
	return m
}

func (m *mouseWidget) MouseIn(ev *desktop.MouseEvent) {
	// Mouse entered widget
}

func (m *mouseWidget) MouseMoved(ev *desktop.MouseEvent) {
	// Ignore mouse events in the top bar area (where buttons are) - approximately first 50 pixels
	// This prevents the mouse widget from interfering with button clicks
	if ev.Position.Y < 50 {
		return // Don't handle mouse events in top bar area
	}

	// Only track mouse position when game is playing (not paused or in menu)
	if m.game.state == StatePlaying {
		// Always track mouse position for game area
		// Convert to game coordinates (accounting for any offset)
		m.game.mouseX = float32(ev.Position.X)
		// Enable mouse control if no keys are pressed
		if !m.game.keys[fyne.KeyLeft] && !m.game.keys[fyne.KeyRight] {
			m.game.useMouse = true
		}
	}
}

// Note: We don't implement MouseDown or MouseUp because:
// 1. We only need MouseMoved for paddle control
// 2. Not implementing MouseDown/MouseUp allows button clicks to pass through to buttons below
// 3. MouseMoved already tracks position, so we don't need MouseDown for that
// 4. Implementing MouseDown/MouseUp would capture clicks even if we return early

func (m *mouseWidget) MouseOut() {
	// Mouse left widget - keep last mouse position but don't force mouse control
}

type mouseWidgetRenderer struct {
	rect   *canvas.Rectangle
	widget *mouseWidget
}

func (r *mouseWidgetRenderer) Layout(size fyne.Size) {
	r.rect.Resize(size)
}

func (r *mouseWidgetRenderer) MinSize() fyne.Size {
	// Cover full game area (top bar is now separate, so this only covers game area)
	return fyne.NewSize(windowWidth, windowHeight)
}

func (r *mouseWidgetRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.rect}
}

func (r *mouseWidgetRenderer) Refresh() {
	// Nothing to refresh for transparent rectangle
}

func (r *mouseWidgetRenderer) Destroy() {
	// Nothing to destroy
}

func (m *mouseWidget) CreateRenderer() fyne.WidgetRenderer {
	// Create a transparent rectangle that covers the entire area
	rect := canvas.NewRectangle(color.Transparent)
	return &mouseWidgetRenderer{
		rect:   rect,
		widget: m,
	}
}

func (m *mouseWidget) MinSize() fyne.Size {
	// Cover full game area (top bar is now separate, so this only covers game area)
	return fyne.NewSize(windowWidth, windowHeight)
}

func (m *mouseWidget) Move(pos fyne.Position) {
	m.BaseWidget.Move(pos)
}

type GameState int

const (
	StateMenu GameState = iota
	StatePlaying
	StatePaused
	StateGameOver
	StateHighScores
)

// SoundManager handles sound playback
type SoundManager struct {
	soundsEnabled bool
	wheeHooData   []byte
	uhOhData      []byte
	sampleRate    beep.SampleRate
	initialized   bool
}

// NewSoundManager creates a new sound manager
func NewSoundManager() *SoundManager {
	sm := &SoundManager{
		soundsEnabled: true, // Default to enabled
		sampleRate:    beep.SampleRate(44100),
		wheeHooData:   soundWheeHooData,
		uhOhData:      soundUhOhData,
	}

	// Initialize speaker
	err := speaker.Init(sm.sampleRate, sm.sampleRate.N(time.Second/10))
	if err != nil {
		// If speaker init fails, disable sounds
		sm.soundsEnabled = false
		return sm
	}

	sm.initialized = true
	return sm
}

func (sm *SoundManager) PlayWheeHoo() {
	if !sm.soundsEnabled || !sm.initialized || len(sm.wheeHooData) == 0 {
		return
	}

	// Decode a fresh stream each time
	reader := bytes.NewReader(sm.wheeHooData)
	streamer, format, err := mp3.Decode(io.NopCloser(reader))
	if err != nil {
		return
	}

	// Resample if needed
	var resampled beep.Streamer = streamer
	if format.SampleRate != sm.sampleRate {
		resampled = beep.Resample(4, format.SampleRate, sm.sampleRate, streamer)
	}

	// Play sound and close streamer when done
	speaker.Play(beep.Seq(resampled, beep.Callback(func() {
		if closer, ok := streamer.(beep.StreamSeekCloser); ok {
			closer.Close()
		}
	})))
}

func (sm *SoundManager) PlayUhOh() {
	if !sm.soundsEnabled || !sm.initialized || len(sm.uhOhData) == 0 {
		return
	}

	// Decode a fresh stream each time
	reader := bytes.NewReader(sm.uhOhData)
	streamer, format, err := mp3.Decode(io.NopCloser(reader))
	if err != nil {
		return
	}

	// Resample if needed
	var resampled beep.Streamer = streamer
	if format.SampleRate != sm.sampleRate {
		resampled = beep.Resample(4, format.SampleRate, sm.sampleRate, streamer)
	}

	// Play sound and close streamer when done
	speaker.Play(beep.Seq(resampled, beep.Callback(func() {
		if closer, ok := streamer.(beep.StreamSeekCloser); ok {
			closer.Close()
		}
	})))
}

func (sm *SoundManager) SetEnabled(enabled bool) {
	sm.soundsEnabled = enabled
}

func (sm *SoundManager) IsEnabled() bool {
	return sm.soundsEnabled
}

type Game struct {
	state        GameState
	paddleX      float32
	paddleY      float32
	ballX        float32
	ballY        float32
	ballVelX     float32
	ballVelY     float32
	bricks       [][]bool
	bricksLeft   int
	score        int
	lives        int
	level        int        // Current level (starts at 1)
	difficulty   Difficulty // Current difficulty level
	keys         map[fyne.KeyName]bool
	keyLastPress map[fyne.KeyName]time.Time // Track when keys were last pressed
	mouseX       float32                    // Mouse/trackpad X position for paddle control
	useMouse     bool                       // Whether to use mouse for paddle control
	prefs        fyne.Preferences
	highScores   []HighScore
	soundManager *SoundManager
}

func NewGame(prefs fyne.Preferences) *Game {
	soundManager := NewSoundManager()
	soundsEnabled := prefs.BoolWithFallback("soundsEnabled", true)
	soundManager.SetEnabled(soundsEnabled)

	g := &Game{
		state:        StateMenu,
		paddleX:      float32(windowWidth-paddleWidth) / 2,
		paddleY:      float32(windowHeight - 50),
		ballX:        float32(windowWidth) / 2,
		ballY:        float32(windowHeight - 80),
		ballVelX:     ballSpeed,
		ballVelY:     -ballSpeed,
		bricks:       make([][]bool, brickRows),
		bricksLeft:   brickRows * brickCols,
		score:        0,
		lives:        difficultyLives[DifficultyNormal], // Default to Normal difficulty
		level:        1,                                 // Start at level 1
		difficulty:   DifficultyNormal,
		keys:         make(map[fyne.KeyName]bool),
		keyLastPress: make(map[fyne.KeyName]time.Time),
		mouseX:       float32(windowWidth) / 2,
		useMouse:     true, // Start with mouse control enabled
		prefs:        prefs,
		highScores:   loadHighScores(prefs),
		soundManager: soundManager,
	}

	// Initialize bricks
	for i := range g.bricks {
		g.bricks[i] = make([]bool, brickCols)
		for j := range g.bricks[i] {
			g.bricks[i][j] = true
		}
	}

	return g
}

// Level-based game parameters
func (g *Game) GetBrickRows() int {
	// Start with 5 rows, add 1 row every 2 levels
	return brickRows + (g.level-1)/2
}

func (g *Game) GetPaddleWidth() float32 {
	// Start at 100px, reduce by 8px per level (minimum 40px)
	width := float32(paddleWidth) - float32(g.level-1)*8
	if width < 40 {
		width = 40
	}
	return width
}

func (g *Game) GetBallSpeed() float32 {
	// Start at ballSpeed (5), increase by 0.5 per level
	return ballSpeed + float32(g.level-1)*0.5
}

func (g *Game) Start() {
	g.state = StatePlaying
	g.ResetBall()
	g.ResetBricks()
	g.score = 0
	g.lives = difficultyLives[g.difficulty]
}

func (g *Game) SetDifficulty(diff Difficulty) {
	g.difficulty = diff
	g.lives = difficultyLives[diff]
}

func (g *Game) ResetBall() {
	g.ballX = float32(windowWidth) / 2
	g.ballY = float32(windowHeight - 80)
	// Use level-based ball speed
	currentSpeed := g.GetBallSpeed()
	// Randomize initial direction
	angle := (rand.Float32() - 0.5) * 0.5 // -0.25 to 0.25 radians
	g.ballVelX = currentSpeed * float32(math.Cos(float64(angle)))
	g.ballVelY = -currentSpeed * float32(math.Sin(float64(angle)))
	if g.ballVelY > 0 {
		g.ballVelY = -g.ballVelY
	}
	// Ensure minimum velocity components
	minVerticalSpeed := float32(1.5)
	if math.Abs(float64(g.ballVelY)) < float64(minVerticalSpeed) {
		if g.ballVelY >= 0 {
			g.ballVelY = minVerticalSpeed
		} else {
			g.ballVelY = -minVerticalSpeed
		}
	}
}

func (g *Game) ResetBricks() {
	// Use level-based number of rows
	rows := g.GetBrickRows()
	// Resize bricks array if needed
	if len(g.bricks) < rows {
		// Expand bricks array
		oldRows := len(g.bricks)
		g.bricks = append(g.bricks, make([][]bool, rows-oldRows)...)
		for i := oldRows; i < rows; i++ {
			g.bricks[i] = make([]bool, brickCols)
		}
	}
	// Reset all bricks
	for i := 0; i < rows; i++ {
		if g.bricks[i] == nil {
			g.bricks[i] = make([]bool, brickCols)
		}
		for j := range g.bricks[i] {
			g.bricks[i][j] = true
		}
	}
	g.bricksLeft = rows * brickCols
}

func (g *Game) NextLevel() {
	g.level++
	g.ResetBricks()
	// Adjust paddle position for new width (center it)
	currentPaddleWidth := g.GetPaddleWidth()
	g.paddleX = float32(windowWidth) - currentPaddleWidth
	g.paddleX = g.paddleX / 2 // Center the paddle
	g.ResetBall()
	// Award bonus points for completing level
	levelBonus := g.level * 100
	g.score += levelBonus
	// Play level start sound
	if g.soundManager != nil {
		g.soundManager.PlayWheeHoo()
	}
}

func (g *Game) Update() {
	if g.state != StatePlaying {
		return
	}

	// Get level-based paddle width (used throughout this function)
	currentPaddleWidth := g.GetPaddleWidth()

	// Clear keys that haven't been refreshed recently (fallback for stuck keys)
	now := time.Now()
	for key, lastPress := range g.keyLastPress {
		if now.Sub(lastPress) > time.Millisecond*200 {
			// Key hasn't been pressed in 200ms, clear it
			g.keys[key] = false
		}
	}

	// Update paddle position
	// Check keyboard input first (higher priority)
	leftPressed := g.keys[fyne.KeyLeft]
	rightPressed := g.keys[fyne.KeyRight]

	if leftPressed || rightPressed {
		// Use arrow keys - disable mouse control when keys are pressed
		g.useMouse = false
		if leftPressed {
			g.paddleX -= paddleSpeed
		}
		if rightPressed {
			g.paddleX += paddleSpeed
		}
	} else if g.useMouse && g.mouseX >= 0 && g.mouseX <= float32(windowWidth) {
		// No keys pressed AND mouse control is enabled - use mouse/trackpad
		// Only use mouse if useMouse flag is true (prevents bouncing when switching from keys to mouse)
		// Use mouse/trackpad - center paddle on mouse X position
		targetX := g.mouseX - currentPaddleWidth/2
		// Smooth movement towards mouse position
		diff := targetX - g.paddleX
		if math.Abs(float64(diff)) > 1 {
			if diff > 0 {
				g.paddleX += paddleSpeed
			} else {
				g.paddleX -= paddleSpeed
			}
		} else {
			g.paddleX = targetX
		}
	}

	// Clamp paddle position to window bounds
	if g.paddleX < 0 {
		g.paddleX = 0
	}
	if g.paddleX > float32(windowWidth)-currentPaddleWidth {
		g.paddleX = float32(windowWidth) - currentPaddleWidth
	}

	// Update ball position
	g.ballX += g.ballVelX
	g.ballY += g.ballVelY

	// Ball collision with walls
	if g.ballX <= 0 || g.ballX >= float32(windowWidth-ballSize) {
		g.ballVelX = -g.ballVelX
		g.ballX = float32(math.Max(0, math.Min(float64(g.ballX), float64(windowWidth-ballSize))))
		// Ensure ball always has vertical component (prevent horizontal-only bounce)
		minVerticalSpeed := float32(1.5)
		if math.Abs(float64(g.ballVelY)) < float64(minVerticalSpeed) {
			if g.ballVelY >= 0 {
				g.ballVelY = minVerticalSpeed
			} else {
				g.ballVelY = -minVerticalSpeed
			}
		}
	}
	if g.ballY <= 0 {
		g.ballVelY = -g.ballVelY
		g.ballY = 0
		// Ensure ball always has horizontal component
		minHorizontalSpeed := float32(1.5)
		if math.Abs(float64(g.ballVelX)) < float64(minHorizontalSpeed) {
			if g.ballVelX >= 0 {
				g.ballVelX = minHorizontalSpeed
			} else {
				g.ballVelX = -minHorizontalSpeed
			}
		}
	}

	// Ball collision with paddle
	paddleTop := g.paddleY
	paddleBottom := g.paddleY + paddleHeight
	paddleLeft := g.paddleX
	paddleRight := g.paddleX + currentPaddleWidth

	if g.ballY+ballSize >= paddleTop && g.ballY <= paddleBottom &&
		g.ballX+ballSize >= paddleLeft && g.ballX <= paddleRight {
		// Calculate hit position on paddle (0.0 to 1.0, center is 0.5)
		hitPos := (g.ballX + ballSize/2 - g.paddleX) / currentPaddleWidth
		// Adjust angle based on where ball hits paddle
		angle := (hitPos - 0.5) * 1.5 // -0.75 to 0.75 radians
		speed := float32(math.Sqrt(float64(g.ballVelX*g.ballVelX + g.ballVelY*g.ballVelY)))
		g.ballVelX = speed * float32(math.Sin(float64(angle)))
		g.ballVelY = -speed * float32(math.Cos(float64(angle)))
		g.ballY = paddleTop - ballSize
	}

	// Ball collision with bricks (use level-based rows)
	brickStartX := float32((windowWidth - (brickCols*(brickWidth+brickSpacing) - brickSpacing)) / 2)
	brickStartY := float32(50)
	rows := g.GetBrickRows()

	for i := 0; i < rows && i < len(g.bricks); i++ {
		if g.bricks[i] == nil {
			continue
		}
		for j := 0; j < brickCols && j < len(g.bricks[i]); j++ {
			if !g.bricks[i][j] {
				continue
			}

			brickX := brickStartX + float32(j*(brickWidth+brickSpacing))
			brickY := brickStartY + float32(i*(brickHeight+brickSpacing))
			brickRight := brickX + brickWidth
			brickBottom := brickY + brickHeight

			// Check collision
			if g.ballX+ballSize >= brickX && g.ballX <= brickRight &&
				g.ballY+ballSize >= brickY && g.ballY <= brickBottom {
				// Brick hit!
				g.bricks[i][j] = false
				g.bricksLeft--
				g.score += 10

				// Determine which side was hit
				ballCenterX := g.ballX + ballSize/2
				ballCenterY := g.ballY + ballSize/2
				brickCenterX := brickX + brickWidth/2
				brickCenterY := brickY + brickHeight/2

				dx := ballCenterX - brickCenterX
				dy := ballCenterY - brickCenterY

				if math.Abs(float64(dx)) > math.Abs(float64(dy)) {
					// Horizontal collision
					g.ballVelX = -g.ballVelX
				} else {
					// Vertical collision
					g.ballVelY = -g.ballVelY
				}

				// Ensure ball always has both velocity components (prevent horizontal-only bounce)
				minVerticalSpeed := float32(1.5)
				minHorizontalSpeed := float32(1.5)
				if math.Abs(float64(g.ballVelY)) < float64(minVerticalSpeed) {
					if g.ballVelY >= 0 {
						g.ballVelY = minVerticalSpeed
					} else {
						g.ballVelY = -minVerticalSpeed
					}
				}
				if math.Abs(float64(g.ballVelX)) < float64(minHorizontalSpeed) {
					if g.ballVelX >= 0 {
						g.ballVelX = minHorizontalSpeed
					} else {
						g.ballVelX = -minHorizontalSpeed
					}
				}

				// Only process one collision per frame
				goto collisionDone
			}
		}
	}
collisionDone:

	// Check if ball fell off bottom
	if g.ballY > float32(windowHeight) {
		g.lives--
		if g.lives <= 0 {
			g.GameOver()
		} else {
			g.ResetBall()
		}
	}

	// Check if all bricks are broken - advance to next level
	if g.bricksLeft == 0 {
		g.NextLevel()
	}
}

func (g *Game) Win() {
	g.state = StateGameOver
	g.saveHighScore()
	// Play win sound
	if g.soundManager != nil {
		g.soundManager.PlayWheeHoo()
	}
}

func (g *Game) GameOver() {
	g.state = StateGameOver
	g.saveHighScore()
	// Play game over sound
	if g.soundManager != nil {
		g.soundManager.PlayUhOh()
	}
}

func (g *Game) saveHighScore() {
	// Add current score, level, and lives remaining to high scores
	g.highScores = append(g.highScores, HighScore{Score: g.score, Level: g.level, Lives: g.lives})

	// Sort in descending order by score (then by level, then by lives if scores/levels are equal)
	sort.Slice(g.highScores, func(i, j int) bool {
		if g.highScores[i].Score != g.highScores[j].Score {
			return g.highScores[i].Score > g.highScores[j].Score
		}
		// If scores are equal, sort by level (higher level first)
		if g.highScores[i].Level != g.highScores[j].Level {
			return g.highScores[i].Level > g.highScores[j].Level
		}
		// If scores and levels are equal, sort by lives remaining (more lives first)
		return g.highScores[i].Lives > g.highScores[j].Lives
	})

	// Keep only top 5
	if len(g.highScores) > maxHighScores {
		g.highScores = g.highScores[:maxHighScores]
	}

	// Save to preferences
	saveHighScores(g.prefs, g.highScores)
}

func (g *Game) ResetHighScores() {
	g.highScores = []HighScore{}
	saveHighScores(g.prefs, g.highScores)
}

func (g *Game) Pause() {
	if g.state == StatePlaying {
		g.state = StatePaused
	}
}

func (g *Game) Resume() {
	if g.state == StatePaused {
		g.state = StatePlaying
	}
}

func (g *Game) TogglePause() {
	if g.state == StatePlaying {
		g.Pause()
	} else if g.state == StatePaused {
		g.Resume()
	}
}

func loadHighScores(prefs fyne.Preferences) []HighScore {
	scores := make([]HighScore, 0, maxHighScores)
	for i := 0; i < maxHighScores; i++ {
		score := prefs.Int(fmt.Sprintf("highscore_%d", i))
		level := prefs.Int(fmt.Sprintf("highlevel_%d", i))
		lives := prefs.Int(fmt.Sprintf("highlives_%d", i))
		if score > 0 {
			scores = append(scores, HighScore{Score: score, Level: level, Lives: lives})
		}
	}
	return scores
}

func saveHighScores(prefs fyne.Preferences, scores []HighScore) {
	for i := 0; i < maxHighScores; i++ {
		scoreKey := fmt.Sprintf("highscore_%d", i)
		levelKey := fmt.Sprintf("highlevel_%d", i)
		livesKey := fmt.Sprintf("highlives_%d", i)
		if i < len(scores) {
			prefs.SetInt(scoreKey, scores[i].Score)
			prefs.SetInt(levelKey, scores[i].Level)
			prefs.SetInt(livesKey, scores[i].Lives)
		} else {
			prefs.SetInt(scoreKey, 0)
			prefs.SetInt(levelKey, 0)
			prefs.SetInt(livesKey, 0)
		}
	}
}

// AppState holds application-wide state including window tracking
type AppState struct {
	app              fyne.App
	window           fyne.Window
	game             *Game
	openDialogs      map[string]fyne.Window
	childWindows     []fyne.Window
	helpWindow       fyne.Window
	aboutWindow      fyne.Window
	updateWindow     fyne.Window
	systemTrayActive bool
	closing          bool // Track if app is closing to prevent fyne.Do errors
}

// centerDialogOnMainWindow positions a dialog window relative to the main window
// to ensure it appears on the same display. Fyne's CenterOnScreen() centers on
// the monitor where the window is currently positioned, so we show the dialog
// first to ensure it's on the same display as the main window, then center it.
func (a *AppState) centerDialogOnMainWindow(dialogWindow fyne.Window) {
	if a.window == nil {
		dialogWindow.CenterOnScreen()
		return
	}
	// Show the dialog first (it will appear on the same display as the main window)
	// then center it on that display
	dialogWindow.Show()
	dialogWindow.CenterOnScreen()
}

// showOrFocusDialog checks if a dialog with the given title is already open.
// If it exists, brings it to front. Otherwise, returns nil.
func (a *AppState) showOrFocusDialog(title string) fyne.Window {
	if existingWindow, exists := a.openDialogs[title]; exists {
		if existingWindow != nil {
			// Try to check if window is still valid by checking Content
			// If this panics or fails, the window is invalid
			defer func() {
				if r := recover(); r != nil {
					// Window is invalid, clean up
					delete(a.openDialogs, title)
					for i, w := range a.childWindows {
						if w == existingWindow {
							a.childWindows = append(a.childWindows[:i], a.childWindows[i+1:]...)
							break
						}
					}
				}
			}()
			// Check if window is still valid
			if existingWindow.Content() != nil {
				// Window exists and is valid - show it and bring to front
				existingWindow.Show()
				existingWindow.RequestFocus()
				return existingWindow
			} else {
				// Window is no longer valid, clean up
				delete(a.openDialogs, title)
				// Also remove from childWindows
				for i, w := range a.childWindows {
					if w == existingWindow {
						a.childWindows = append(a.childWindows[:i], a.childWindows[i+1:]...)
						break
					}
				}
			}
		} else {
			// Window reference is nil, clean up
			delete(a.openDialogs, title)
		}
	}
	return nil
}

// registerDialog registers a dialog window by its title to prevent duplicates
func (a *AppState) registerDialog(window fyne.Window) {
	title := window.Title()
	a.openDialogs[title] = window
	a.registerChildWindow(window)
}

// registerChildWindow adds a window to the tracking list
func (a *AppState) registerChildWindow(window fyne.Window) {
	a.childWindows = append(a.childWindows, window)
}

func main() {
	myApp := app.NewWithID("com.krankybear.breakout")

	// Set app icon
	myApp.SetIcon(resourceKrankyBearBeanieMultiColorPng)

	myWindow := myApp.NewWindow(appName)
	myWindow.SetIcon(resourceKrankyBearBeanieMultiColorPng)
	myWindow.Resize(fyne.NewSize(windowWidth, windowHeight))
	myWindow.CenterOnScreen()
	myWindow.SetFixedSize(true) // Prevent window resizing

	prefs := myApp.Preferences()
	game := NewGame(prefs)

	// Initialize app state
	appState := &AppState{
		app:          myApp,
		window:       myWindow,
		game:         game,
		openDialogs:  make(map[string]fyne.Window),
		childWindows: []fyne.Window{},
	}

	// Create game canvas - use fixed window dimensions
	// Create game canvas with mouse support
	gameCanvas := canvas.NewRaster(func(w, h int) image.Image {
		// Use fixed window dimensions instead of actual widget size
		w = windowWidth
		h = windowHeight
		img := image.NewRGBA(image.Rect(0, 0, w, h))

		if game.state == StatePlaying || game.state == StatePaused {
			// Draw background
			bgColor := color.RGBA{20, 20, 40, 255}
			for y := 0; y < h; y++ {
				for x := 0; x < w; x++ {
					img.Set(x, y, bgColor)
				}
			}

			// Draw paddle (use level-based width)
			paddleX := int(game.paddleX)
			paddleY := int(game.paddleY)
			currentPaddleWidth := int(game.GetPaddleWidth())
			paddleColor := color.RGBA{100, 200, 255, 255}
			for y := paddleY; y < paddleY+paddleHeight && y < h; y++ {
				if y >= 0 {
					for x := paddleX; x < paddleX+currentPaddleWidth && x < w; x++ {
						if x >= 0 {
							img.Set(x, y, paddleColor)
						}
					}
				}
			}

			// Draw ball
			ballX := int(game.ballX)
			ballY := int(game.ballY)
			ballColor := color.RGBA{255, 255, 255, 255}
			for y := ballY; y < ballY+ballSize && y < h; y++ {
				if y >= 0 {
					for x := ballX; x < ballX+ballSize && x < w; x++ {
						if x >= 0 {
							img.Set(x, y, ballColor)
						}
					}
				}
			}

			// Draw bricks (use level-based rows)
			brickStartX := (w - (brickCols*(brickWidth+brickSpacing) - brickSpacing)) / 2
			brickStartY := 50
			rows := game.GetBrickRows()

			for i := 0; i < rows && i < len(game.bricks); i++ {
				if game.bricks[i] == nil {
					continue
				}
				for j := 0; j < brickCols && j < len(game.bricks[i]); j++ {
					if !game.bricks[i][j] {
						continue
					}

					brickX := brickStartX + j*(brickWidth+brickSpacing)
					brickY := brickStartY + i*(brickHeight+brickSpacing)

					// Color based on row
					// Original 5 rows: red, orange, green, blue, purple
					// Extra rows (6+): different colors (yellow, cyan, pink, etc.)
					var brickColor color.RGBA
					switch i {
					case 0:
						brickColor = color.RGBA{255, 100, 100, 255} // Red
					case 1:
						brickColor = color.RGBA{255, 200, 100, 255} // Orange
					case 2:
						brickColor = color.RGBA{100, 255, 100, 255} // Green
					case 3:
						brickColor = color.RGBA{100, 200, 255, 255} // Blue
					case 4:
						brickColor = color.RGBA{200, 100, 255, 255} // Purple
					case 5:
						brickColor = color.RGBA{255, 255, 100, 255} // Yellow
					case 6:
						brickColor = color.RGBA{100, 255, 255, 255} // Cyan
					case 7:
						brickColor = color.RGBA{255, 150, 200, 255} // Pink
					case 8:
						brickColor = color.RGBA{200, 255, 150, 255} // Light green
					case 9:
						brickColor = color.RGBA{255, 180, 100, 255} // Light orange
					default:
						// For rows 10+, cycle through colors
						colors := []color.RGBA{
							{255, 255, 100, 255}, // Yellow
							{100, 255, 255, 255}, // Cyan
							{255, 150, 200, 255}, // Pink
							{200, 255, 150, 255}, // Light green
							{255, 180, 100, 255}, // Light orange
						}
						brickColor = colors[i%len(colors)]
					}

					for y := brickY; y < brickY+brickHeight && y < h; y++ {
						if y >= 0 {
							for x := brickX; x < brickX+brickWidth && x < w; x++ {
								if x >= 0 {
									img.Set(x, y, brickColor)
								}
							}
						}
					}
				}
			}
		}

		return img
	})
	gameCanvas.Resize(fyne.NewSize(windowWidth, windowHeight))

	// Create UI elements
	scoreLabel := widget.NewLabel("Score: 0")
	scoreLabel.Alignment = fyne.TextAlignCenter
	livesLabel := widget.NewLabel("Lives: 3")
	livesLabel.Alignment = fyne.TextAlignCenter
	levelLabel := widget.NewLabel("Level: 1")
	levelLabel.Alignment = fyne.TextAlignCenter

	// Keyboard widget for input handling (create early so it can be referenced)
	kbWidget := newKeyboardWidget(game, myWindow)

	// Mouse widget for paddle control (create early so it can be referenced)
	mouseWidget := newMouseWidget(game)

	// Menu screen
	menuTitle := widget.NewLabel("KrankyBear Breakout")
	menuTitle.TextStyle = fyne.TextStyle{Bold: true}
	menuTitle.Alignment = fyne.TextAlignCenter

	// Create start button with placeholder callback (will be updated after updateUI is defined)
	startButton := widget.NewButton("Start Game", func() {
		game.Start()
		scoreLabel.SetText(fmt.Sprintf("Score: %d", game.score))
		livesLabel.SetText(fmt.Sprintf("Lives: %d", game.lives))
	})

	highScoresButton := widget.NewButton("High Scores", func() {
		game.state = StateHighScores
		appState.showHighScores(game.highScores, func() {
			game.state = StateMenu
		}, func() {
			game.ResetHighScores()
			game.highScores = loadHighScores(game.prefs)
		})
	})

	quitButton := widget.NewButton("Quit", func() {
		appState.closing = true
		// Close all child windows first
		for _, w := range appState.childWindows {
			if w != nil {
				w.Close()
			}
		}
		// Clean up system tray if active
		if desk, ok := myApp.(desktop.App); ok && appState.systemTrayActive {
			appState.systemTrayActive = false
			defer func() {
				if r := recover(); r != nil {
					// Ignore panic - app is closing anyway
				}
			}()
			desk.SetSystemTrayMenu(nil)
		}
		// Quit the application
		myApp.Quit()
	})

	// Difficulty selection
	difficultyLabel := widget.NewLabel("Difficulty:")
	difficultyLabel.Alignment = fyne.TextAlignCenter
	difficultyRadio := widget.NewRadioGroup([]string{"Normal (3 lives)", "Medium (5 lives)", "Easy (8 lives)"}, func(selected string) {
		switch selected {
		case "Normal (3 lives)":
			game.SetDifficulty(DifficultyNormal)
		case "Medium (5 lives)":
			game.SetDifficulty(DifficultyMedium)
		case "Easy (8 lives)":
			game.SetDifficulty(DifficultyEasy)
		}
	})
	difficultyRadio.SetSelected("Normal (3 lives)") // Default to Normal

	// Sounds toggle
	soundsCheck := widget.NewCheck("Sounds", func(checked bool) {
		if game.soundManager != nil {
			game.soundManager.SetEnabled(checked)
			game.prefs.SetBool("soundsEnabled", checked)
		}
	})
	soundsCheck.SetChecked(game.soundManager != nil && game.soundManager.IsEnabled())
	difficultyRadio.Horizontal = true

	menuContent := container.NewVBox(
		menuTitle,
		widget.NewLabel(""),
		difficultyLabel,
		difficultyRadio,
		widget.NewLabel(""),
		soundsCheck,
		widget.NewLabel(""),
		startButton,
		highScoresButton,
		quitButton,
	)
	menuContainer := container.NewCenter(menuContent)

	// Game over screen
	gameOverLabel := widget.NewLabel("")
	gameOverLabel.Alignment = fyne.TextAlignCenter
	gameOverLabel.TextStyle = fyne.TextStyle{Bold: true}

	menuButton := widget.NewButton("Back to Menu", func() {
		game.state = StateMenu
		scoreLabel.SetText("Score: 0")
		livesLabel.SetText("Lives: 3")
	})

	restartButton := widget.NewButton("Play Again", func() {
		game.Start()
		scoreLabel.SetText(fmt.Sprintf("Score: %d", game.score))
		livesLabel.SetText(fmt.Sprintf("Lives: %d", game.lives))
	})

	gameOverContent := container.NewVBox(
		gameOverLabel,
		widget.NewLabel(""),
		restartButton,
		menuButton,
	)
	gameOverContainer := container.NewCenter(gameOverContent)

	// Pause overlay
	pauseLabel := widget.NewLabel("PAUSED")
	pauseLabel.Alignment = fyne.TextAlignCenter
	pauseLabel.TextStyle = fyne.TextStyle{Bold: true}
	pauseOverlay := container.NewCenter(container.NewVBox(
		pauseLabel,
		widget.NewLabel("Press P or Space to resume"),
	))
	pauseContainer := container.NewStack(
		container.NewWithoutLayout(), // Transparent background
		pauseOverlay,
	)

	// Pause/Resume button (dynamically changes text)
	// Declare before topBar so it can be used there
	var pauseButton *widget.Button
	// Store reference to updateUI for button callback
	var updateUIRef func()
	pauseButton = widget.NewButton("Pause", func() {
		if game.state == StatePlaying || game.state == StatePaused {
			game.TogglePause()
			// Update button text based on new state immediately
			if game.state == StatePaused {
				pauseButton.SetText("Resume")
			} else {
				pauseButton.SetText("Pause")
			}
			// Trigger UI update to show pause overlay if needed
			if !appState.closing && updateUIRef != nil {
				fyne.Do(updateUIRef)
			}
		}
	})
	// Initially disable the button (only enable when game is playing)
	pauseButton.Disable()

	// Main content container
	// Separate topBar from game content so mouseWidget doesn't cover buttons
	topBar := container.NewHBox(scoreLabel, livesLabel, levelLabel, pauseButton)
	// Game content without top bar (top bar will be added separately in Border)
	gameContent := container.NewStack(gameCanvas)

	mainContainer := container.NewStack()

	// Update function (declare first to avoid circular reference)
	var updateUI func()
	updateUI = func() {
		// Store reference for button callback
		updateUIRef = updateUI
		mainContainer.RemoveAll()

		// Update start button callback to trigger UI refresh
		startButton.OnTapped = func() {
			if appState.closing {
				return
			}
			game.Start()
			scoreLabel.SetText(fmt.Sprintf("Score: %d", game.score))
			livesLabel.SetText(fmt.Sprintf("Lives: %d", game.lives))
			pauseButton.Enable()
			pauseButton.SetText("Pause")
			if !appState.closing {
				fyne.Do(updateUI)
			}
		}

		switch game.state {
		case StateMenu:
			// Disable pause button in menu
			pauseButton.Disable()
			mainContainer.Add(menuContainer)
		case StatePlaying:
			// Enable and update button text for playing state
			pauseButton.Enable()
			pauseButton.SetText("Pause")
			// Create content with overlays, but top bar separate
			// This allows mouseWidget to only cover game area, not buttons
			contentWithOverlays := container.NewStack(gameContent, kbWidget, mouseWidget)
			contentWithTopBar := container.NewBorder(
				topBar,
				nil,
				nil,
				nil,
				contentWithOverlays,
			)
			mainContainer.Add(contentWithTopBar)
			scoreLabel.SetText(fmt.Sprintf("Score: %d", game.score))
			livesLabel.SetText(fmt.Sprintf("Lives: %d", game.lives))
			levelLabel.SetText(fmt.Sprintf("Level: %d", game.level))
			// Focus keyboard widget for arrow key input (with delay to ensure it's in content tree)
			go func() {
				time.Sleep(time.Millisecond * 150)
				if !appState.closing {
					fyne.Do(func() {
						if appState.closing || game.state != StatePlaying {
							return
						}
						// Focus the keyboard widget to receive key events
						myWindow.Canvas().Focus(kbWidget)
					})
				}
			}()
		case StatePaused:
			// Enable and update button text for paused state
			pauseButton.Enable()
			pauseButton.SetText("Resume")
			// Create content with pause overlay and overlays, but top bar separate
			// This allows mouseWidget to only cover game area, not buttons
			contentWithOverlays := container.NewStack(gameContent, pauseContainer, kbWidget, mouseWidget)
			contentWithTopBar := container.NewBorder(
				topBar,
				nil,
				nil,
				nil,
				contentWithOverlays,
			)
			mainContainer.Add(contentWithTopBar)
			scoreLabel.SetText(fmt.Sprintf("Score: %d", game.score))
			livesLabel.SetText(fmt.Sprintf("Lives: %d", game.lives))
			levelLabel.SetText(fmt.Sprintf("Level: %d", game.level))
			// Try to focus keyboard widget for resume key input
			go func() {
				time.Sleep(time.Millisecond * 100)
				if !appState.closing {
					fyne.Do(func() {
						if appState.closing || game.state != StatePaused {
							return
						}
						// Focus the keyboard widget to receive key events
						myWindow.Canvas().Focus(kbWidget)
					})
				}
			}()
		case StateGameOver:
			// Hide pause button in game over state (or keep it but disable)
			pauseButton.SetText("Pause")
			pauseButton.Disable()
			if game.bricksLeft == 0 {
				gameOverLabel.SetText(fmt.Sprintf("You Win!\nFinal Score: %d", game.score))
			} else {
				gameOverLabel.SetText(fmt.Sprintf("Game Over!\nFinal Score: %d", game.score))
			}
			contentWithOverlay := container.NewStack(gameContent, gameOverContainer)
			contentWithTopBar := container.NewBorder(
				topBar,
				nil,
				nil,
				nil,
				contentWithOverlay,
			)
			mainContainer.Add(contentWithTopBar)
		}

		mainContainer.Refresh()
	}

	// Track last state to avoid unnecessary UI updates
	lastState := game.state
	lastScore := game.score
	lastLives := game.lives
	lastLevel := game.level

	// Game loop
	go func() {
		ticker := time.NewTicker(time.Second / 60) // 60 FPS
		defer ticker.Stop()

		for range ticker.C {
			// Stop game loop if app is closing
			if appState.closing {
				return
			}

			game.Update()

			// Only update UI if something changed
			needsUpdate := lastState != game.state || lastScore != game.score || lastLives != game.lives || lastLevel != game.level
			lastState = game.state
			lastScore = game.score
			lastLives = game.lives
			lastLevel = game.level

			// Update canvas on main thread
			// Check if app is closing to prevent fyne.Do errors
			if !appState.closing {
				fyne.Do(func() {
					// Double-check closing flag inside fyne.Do callback
					if appState.closing {
						return
					}
					gameCanvas.Refresh()
					if needsUpdate {
						updateUI()
					} else {
						// Just update labels if score/lives/level changed
						if game.state == StatePlaying || game.state == StatePaused {
							scoreLabel.SetText(fmt.Sprintf("Score: %d", game.score))
							livesLabel.SetText(fmt.Sprintf("Lives: %d", game.lives))
							levelLabel.SetText(fmt.Sprintf("Level: %d", game.level))
						}
					}
				})
			}
		}
	}()

	myWindow.SetContent(mainContainer)
	updateUI()

	// Setup system tray and menu bar
	appState.setupSystemTrayMenu()
	appState.setupMenuBar()

	// Add window-level shortcuts for arrow keys (these work even when widget doesn't have focus)
	// Shortcuts fire repeatedly on key repeat, which is what we want
	leftShortcut := &desktop.CustomShortcut{
		KeyName: fyne.KeyLeft,
	}
	rightShortcut := &desktop.CustomShortcut{
		KeyName: fyne.KeyRight,
	}
	pauseShortcut := &desktop.CustomShortcut{
		KeyName: fyne.KeySpace,
	}
	pKeyShortcut := &desktop.CustomShortcut{
		KeyName: fyne.KeyP,
	}

	// Handle arrow keys - shortcuts fire repeatedly on key repeat
	// These work reliably even without widget focus
	myWindow.Canvas().AddShortcut(leftShortcut, func(shortcut fyne.Shortcut) {
		if game.state == StatePlaying {
			game.keys[fyne.KeyLeft] = true
			game.keyLastPress[fyne.KeyLeft] = time.Now()
			game.useMouse = false // Switch to keyboard control
		}
	})
	myWindow.Canvas().AddShortcut(rightShortcut, func(shortcut fyne.Shortcut) {
		if game.state == StatePlaying {
			game.keys[fyne.KeyRight] = true
			game.keyLastPress[fyne.KeyRight] = time.Now()
			game.useMouse = false // Switch to keyboard control
		}
	})

	// Handle pause shortcuts
	myWindow.Canvas().AddShortcut(pauseShortcut, func(shortcut fyne.Shortcut) {
		if game.state == StatePlaying || game.state == StatePaused {
			game.TogglePause()
			// Update UI to reflect pause state
			if !appState.closing {
				fyne.Do(updateUI)
			}
		}
	})
	myWindow.Canvas().AddShortcut(pKeyShortcut, func(shortcut fyne.Shortcut) {
		if game.state == StatePlaying || game.state == StatePaused {
			game.TogglePause()
			// Update UI to reflect pause state
			if !appState.closing {
				fyne.Do(updateUI)
			}
		}
	})

	// Boss key: F12 - pause game and hide window
	bossKeyShortcut := &desktop.CustomShortcut{
		KeyName: fyne.KeyF12,
	}
	myWindow.Canvas().AddShortcut(bossKeyShortcut, func(shortcut fyne.Shortcut) {
		// Pause the game if playing
		if game.state == StatePlaying {
			game.TogglePause()
			// Update button text
			if pauseButton != nil {
				pauseButton.SetText("Resume")
			}
		}
		// Hide the window
		if myWindow != nil {
			myWindow.Hide()
		}
	})

	// Since shortcuts don't have release events, we rely on the keyboard widget's TypedKeyUp
	// to clear keys when they're released. The widget receives focus and handles both
	// key presses (via shortcuts) and releases (via TypedKeyUp).

	// Handle window close - clean up system tray and quit
	myWindow.SetCloseIntercept(func() {
		appState.closing = true
		// Close all child windows first
		for _, w := range appState.childWindows {
			if w != nil {
				w.Close()
			}
		}
		// Clean up system tray if active (do this after closing windows)
		// Use a goroutine to avoid blocking on system tray cleanup
		go func() {
			time.Sleep(50 * time.Millisecond) // Small delay to let windows close
			if desk, ok := myApp.(desktop.App); ok && appState.systemTrayActive {
				appState.systemTrayActive = false
				// Only set to nil if app is still running
				if !appState.closing {
					return
				}
				// Try to clean up, but don't panic if it fails
				defer func() {
					if r := recover(); r != nil {
						// Ignore panic - app is closing anyway
					}
				}()
				desk.SetSystemTrayMenu(nil)
			}
		}()
		// Quit the application
		myApp.Quit()
	})

	myWindow.ShowAndRun()
}

// showAboutDialog shows the About dialog with image on left and text on right
func (a *AppState) showAboutDialog() {
	aboutTitle := "About"
	if existingWindow := a.showOrFocusDialog(aboutTitle); existingWindow != nil {
		a.aboutWindow = existingWindow
		return
	}

	// Create image - use BeanieMultiColor
	iconImage := canvas.NewImageFromResource(resourceKrankyBearBeanieMultiColorPng)
	iconImage.FillMode = canvas.ImageFillContain
	iconImage.SetMinSize(fyne.NewSize(150, 150))

	// Create GitHub URL
	githubLink, err := url.Parse("https://github.com/" + appGitHubUser + "/" + appGitHubRepo)
	if err != nil {
		fyne.LogError("Could not parse URL", err)
	}
	githubHyperlink := widget.NewHyperlink("https://github.com/"+appGitHubUser+"/"+appGitHubRepo, githubLink)
	githubHyperlink.Alignment = fyne.TextAlignLeading

	// Create text content using RichText for better formatting
	aboutText := widget.NewRichTextFromMarkdown(`# ` + appName + `

**Version:** ` + appVersion + `

**Author:** ` + appAuthor + `

**Copyright:** ` + appCopyright + `

A classic Breakout game built with Go and Fyne.

Enjoy the game!`)

	aboutText.Wrapping = fyne.TextWrapWord

	// Layout: image on left, text on right (left-justified)
	textContainer := container.NewVBox(
		container.NewPadded(aboutText),
		githubHyperlink,
	)
	content := container.NewBorder(
		nil,
		container.NewCenter(widget.NewButton("Close", func() {
			a.aboutWindow.Close()
		})),
		nil,
		nil,
		container.NewHBox(
			container.NewPadded(iconImage),
			textContainer,
		),
	)

	a.aboutWindow = a.app.NewWindow(aboutTitle)
	a.aboutWindow.SetIcon(resourceKrankyBearBeanieMultiColorPng)
	a.aboutWindow.Resize(fyne.NewSize(500, 300))
	a.aboutWindow.SetFixedSize(true)
	a.aboutWindow.SetContent(content)

	// Register dialog before setting callbacks
	a.registerDialog(a.aboutWindow)

	// Set OnClosed callback to properly clean up (called after window is actually closed)
	a.aboutWindow.SetOnClosed(func() {
		title := aboutTitle
		// Clear the reference
		a.aboutWindow = nil
		// Remove from open dialogs
		delete(a.openDialogs, title)
	})

	a.centerDialogOnMainWindow(a.aboutWindow)
	a.aboutWindow.Show()
}

// showHelpDialog shows the Help dialog
func (a *AppState) showHelpDialog() {
	helpTitle := appName + ": Help"
	if existingWindow := a.showOrFocusDialog(helpTitle); existingWindow != nil {
		a.helpWindow = existingWindow
		return
	}

	// Create image - use BeanieMultiColor
	iconImage := canvas.NewImageFromResource(resourceKrankyBearBeanieMultiColorPng)
	iconImage.FillMode = canvas.ImageFillContain
	iconImage.SetMinSize(fyne.NewSize(150, 150))

	// Create GitHub URL
	githubLink, err := url.Parse("https://github.com/" + appGitHubUser + "/" + appGitHubRepo)
	if err != nil {
		fyne.LogError("Could not parse URL", err)
	}
	githubHyperlink := widget.NewHyperlink("https://github.com/"+appGitHubUser+"/"+appGitHubRepo, githubLink)
	githubHyperlink.Alignment = fyne.TextAlignLeading

	// Create text content using RichText for better formatting
	helpText := widget.NewRichTextFromMarkdown(`# How to Play

## Features

- Classic Breakout gameplay: Break bricks with a bouncing ball
- Multiple difficulty levels: Easy (8 lives), Medium (5 lives), Normal (3 lives)
- Progressive levels: Each level adds more bricks, narrower paddle, and faster ball
- High score tracking: Save your best scores with level and lives information
- Sound effects: Optional sound effects for level completion and game over
- Multiple input methods: Use arrow keys or mouse/trackpad to control the paddle

## Controls

**Arrow Keys or Mouse/Trackpad:** Move paddle left and right

**P or Space:** Pause/Resume game

**Z:** Cheat code - Add extra life (deducts 100 points)

**F12:** Boss key - Pause game and hide window instantly

## Gameplay

- Break all bricks to advance to the next level
- Each level increases difficulty with more bricks, narrower paddle, and faster ball
- Lose a life when the ball falls below the paddle
- Game ends when all lives are lost
- High scores are saved automatically

## Difficulty Levels

- **Easy:** 8 lives - Great for beginners
- **Medium:** 5 lives - Balanced challenge
- **Normal:** 3 lives - Classic difficulty

## Menu Options

- **About:** View application information
- **Help:** Show this help dialog
- **Show:** Show the game window
- **Hide:** Hide the game window (access via system tray)

## System Tray

The application runs in the system tray. Right-click the tray icon to access all menu options.`)

	helpText.Wrapping = fyne.TextWrapWord

	// Layout: image on left, text on right (left-justified)
	// Use Border layout to ensure scrollable text fills available space
	scrollableText := container.NewScroll(container.NewPadded(helpText))
	textWithLink := container.NewBorder(
		nil,
		githubHyperlink,
		nil,
		nil,
		scrollableText,
	)
	// Create HBox with image and text, ensuring text expands to fill remaining space
	imageContainer := container.NewPadded(iconImage)
	// Use Border layout for main content to ensure text area expands properly
	content := container.NewBorder(
		nil,
		container.NewCenter(widget.NewButton("Close", func() {
			a.helpWindow.Close()
		})),
		nil,
		nil,
		container.NewBorder(
			nil,
			nil,
			imageContainer, // Image on the LEFT
			nil,
			textWithLink, // Text on the RIGHT, expands to fill remaining space
		),
	)

	a.helpWindow = a.app.NewWindow(helpTitle)
	a.helpWindow.SetIcon(resourceKrankyBearBeanieMultiColorPng)
	a.helpWindow.Resize(fyne.NewSize(700, 500))
	a.helpWindow.SetFixedSize(true)
	a.helpWindow.SetContent(content)

	// Register dialog before setting callbacks
	a.registerDialog(a.helpWindow)

	// Set OnClosed callback to properly clean up (called after window is actually closed)
	a.helpWindow.SetOnClosed(func() {
		title := helpTitle
		// Clear the reference
		a.helpWindow = nil
		// Remove from open dialogs
		delete(a.openDialogs, title)
	})

	a.centerDialogOnMainWindow(a.helpWindow)
	a.helpWindow.Show()
}

// checkForUpdate checks for updates using updater-checker
func (a *AppState) checkForUpdate() {
	updateWindowTitle := appName + ": Update Check"
	if existingWindow := a.showOrFocusDialog(updateWindowTitle); existingWindow != nil {
		a.updateWindow = existingWindow
		return
	}

	// Show checking dialog
	checkingDialog := dialog.NewInformation("Checking for Updates", "Checking for updates...", a.window)
	checkingDialog.Show()

	// Run update check in goroutine to avoid blocking UI
	go func() {
		uc := updatechecker.New(appGitHubUser, appGitHubRepo, appName, appGitHubReleasesURL, 0, false)
		uc.CheckForUpdate(appVersion)

		updtmsg := uc.Message
		updateAvailable := uc.UpdateAvailable

		// Hide checking dialog and show update alert window on main thread
		if !a.closing {
			fyne.Do(func() {
				if a.closing {
					return
				}
				checkingDialog.Hide()
				a.showUpdateAlert(updtmsg, updateAvailable)
			})
		}
	}()
}

// showUpdateAlert shows the update check result
func (a *AppState) showUpdateAlert(updtmsg string, updateAvailable bool) {
	releaseURL := appGitHubReleasesURL
	releaselink, rerr := url.Parse(releaseURL)
	if rerr != nil {
		fyne.LogError("Could not parse URL", rerr)
		releaselink, _ = url.Parse(appGitHubReleasesURL)
	}
	myreleaselink := widget.NewHyperlink(releaseURL, releaselink)
	myreleaselink.Alignment = fyne.TextAlignLeading

	releasenoteslink, rnerr := url.Parse("https://github.com/" + appGitHubUser + "/" + appGitHubRepo + "/blob/allanm/ReleaseNotes.txt")
	if rnerr != nil {
		fyne.LogError("Could not parse URL", rnerr)
	}
	myreleasenoteslink := widget.NewHyperlink("https://github.com/"+appGitHubUser+"/"+appGitHubRepo+"/blob/allanm/ReleaseNotes.txt", releasenoteslink)
	myreleasenoteslink.Alignment = fyne.TextAlignLeading

	// Create image - use BeanieMultiColor
	kbimg := canvas.NewImageFromResource(resourceKrankyBearBeanieMultiColorPng)
	kbimg.FillMode = canvas.ImageFillOriginal

	// Create content
	text := widget.NewLabel(updtmsg)
	text.Wrapping = fyne.TextWrapWord

	openBtn := widget.NewButton("Open Release Page", func() {
		// Open browser to release page
		var cmd *exec.Cmd
		if runtime.GOOS == "windows" {
			cmd = exec.Command("cmd", "/c", "start", releaseURL)
		} else if runtime.GOOS == "linux" {
			cmd = exec.Command("xdg-open", releaseURL)
		} else {
			cmd = exec.Command("open", releaseURL) // macOS
		}
		cmd.Run()
	})

	content := container.NewVBox(
		kbimg,
		text,
		myreleaselink,
		myreleasenoteslink,
		openBtn,
	)

	// Create or update window
	updateWindowTitle := appName + ": Update Check"
	if a.updateWindow == nil {
		a.updateWindow = a.app.NewWindow(updateWindowTitle)
		a.updateWindow.SetIcon(resourceKrankyBearBeanieMultiColorPng)
		a.updateWindow.Resize(fyne.NewSize(500, 300))

		a.registerDialog(a.updateWindow)

		// Set close intercept to properly clean up
		a.updateWindow.SetCloseIntercept(func() {
			windowToClose := a.updateWindow
			title := windowToClose.Title()

			// Remove from child windows
			for i, w := range a.childWindows {
				if w == windowToClose {
					a.childWindows = append(a.childWindows[:i], a.childWindows[i+1:]...)
					break
				}
			}
			// Remove from open dialogs
			delete(a.openDialogs, title)
			// Clear the reference
			a.updateWindow = nil
			windowToClose.Close()
		})
		a.centerDialogOnMainWindow(a.updateWindow)
	}

	a.updateWindow.SetContent(content)
	a.updateWindow.Show()
	a.updateWindow.RequestFocus()
}

// showResetConfirmationDialog shows a confirmation dialog requiring the user to type "KrankyBear"
func (a *AppState) showResetConfirmationDialog(onConfirm func()) {
	confirmTitle := "Confirm Reset High Scores"
	// Check if dialog already exists
	if existingWindow := a.showOrFocusDialog(confirmTitle); existingWindow != nil {
		return
	}

	// Create the confirmation text
	confirmLabel := widget.NewLabel("To reset high scores, please type 'KrankyBear' below:")
	confirmLabel.Wrapping = fyne.TextWrapWord

	// Create text entry for confirmation
	confirmEntry := widget.NewEntry()
	confirmEntry.SetPlaceHolder("Type 'KrankyBear' here...")

	// Create buttons - we'll create the window after setting up buttons
	var confirmWindow fyne.Window
	confirmButton := widget.NewButton("Reset", func() {
		if confirmEntry.Text == "KrankyBear" {
			if onConfirm != nil {
				onConfirm()
			}
			if confirmWindow != nil {
				confirmWindow.Close()
			}
		} else {
			// Show error message
			confirmEntry.SetText("")
			confirmEntry.SetPlaceHolder("Incorrect! Type 'KrankyBear' to confirm...")
		}
	})
	confirmButton.Disable() // Disable until text matches

	cancelButton := widget.NewButton("Cancel", func() {
		if confirmWindow != nil {
			confirmWindow.Close()
		}
	})

	// Enable confirm button only when text matches "KrankyBear"
	confirmEntry.OnChanged = func(text string) {
		if text == "KrankyBear" {
			confirmButton.Enable()
		} else {
			confirmButton.Disable()
		}
	}

	// Handle Enter key in entry field
	confirmEntry.OnSubmitted = func(text string) {
		if text == "KrankyBear" {
			confirmButton.OnTapped()
		}
	}

	// Layout
	buttonContainer := container.NewHBox(
		cancelButton,
		confirmButton,
	)

	dialogContent := container.NewVBox(
		confirmLabel,
		widget.NewLabel(""),
		confirmEntry,
		widget.NewLabel(""),
		buttonContainer,
	)

	// Create custom dialog window
	confirmWindow = a.app.NewWindow("Confirm Reset High Scores")
	confirmWindow.SetIcon(resourceKrankyBearBeanieMultiColorPng)
	confirmWindow.Resize(fyne.NewSize(400, 200))
	confirmWindow.SetContent(container.NewPadded(dialogContent))

	// Update confirm button to close window after confirming
	originalConfirmFunc := confirmButton.OnTapped
	confirmButton.OnTapped = func() {
		if confirmEntry.Text == "KrankyBear" {
			if onConfirm != nil {
				onConfirm()
			}
			confirmWindow.Close()
		} else {
			originalConfirmFunc()
		}
	}

	// Set close intercept to clean up
	confirmWindow.SetCloseIntercept(func() {
		windowToClose := confirmWindow
		title := windowToClose.Title()
		// Remove from child windows
		for i, w := range a.childWindows {
			if w == windowToClose {
				a.childWindows = append(a.childWindows[:i], a.childWindows[i+1:]...)
				break
			}
		}
		// Remove from open dialogs
		delete(a.openDialogs, title)
		windowToClose.Close()
	})

	a.registerDialog(confirmWindow)
	a.centerDialogOnMainWindow(confirmWindow)

	// Focus the entry field after dialog is shown
	go func() {
		time.Sleep(100 * time.Millisecond)
		if !a.closing {
			fyne.Do(func() {
				if !a.closing && confirmWindow != nil && confirmWindow.Content() != nil {
					confirmEntry.FocusGained()
				}
			})
		}
	}()
}

func (a *AppState) showHighScores(scores []HighScore, onClose func(), onReset func()) {
	content := widget.NewLabel("")
	content.Alignment = fyne.TextAlignCenter

	var text string
	if len(scores) == 0 {
		text = "No high scores yet!\nPlay a game to set your first score."
	} else {
		text = "High Scores:\n\n"
		for i, hs := range scores {
			livesText := fmt.Sprintf("%d lives", hs.Lives)
			if hs.Lives == 1 {
				livesText = "1 life"
			}
			text += fmt.Sprintf("%d. Score: %d | Level: %d | %s remaining\n", i+1, hs.Score, hs.Level, livesText)
		}
	}
	content.SetText(text)

	resetButton := widget.NewButton("Reset Scores", func() {
		a.showResetConfirmationDialog(func() {
			if onReset != nil {
				onReset()
			}
			// Update the display
			content.SetText("High scores have been reset.\nPlay a game to set your first score.")
		})
	})

	// Only include reset button - let dialog handle the Close button
	buttonContainer := container.NewHBox(resetButton)

	// Create dialog content
	dialogContent := container.NewVBox(content, buttonContainer)

	// Check if dialog already exists
	highScoresTitle := "High Scores"
	if existingWindow := a.showOrFocusDialog(highScoresTitle); existingWindow != nil {
		return
	}

	// Create custom dialog window
	highScoresWindow := a.app.NewWindow(highScoresTitle)
	highScoresWindow.SetIcon(resourceKrankyBearBeanieMultiColorPng)
	highScoresWindow.Resize(fyne.NewSize(400, 300))
	highScoresWindow.SetContent(container.NewPadded(dialogContent))

	// Set close intercept to clean up and call onClose
	highScoresWindow.SetCloseIntercept(func() {
		windowToClose := highScoresWindow
		title := windowToClose.Title()
		// Remove from child windows
		for i, w := range a.childWindows {
			if w == windowToClose {
				a.childWindows = append(a.childWindows[:i], a.childWindows[i+1:]...)
				break
			}
		}
		// Remove from open dialogs
		delete(a.openDialogs, title)
		if onClose != nil {
			onClose()
		}
		windowToClose.Close()
	})

	a.registerDialog(highScoresWindow)
	a.centerDialogOnMainWindow(highScoresWindow)
}

// setupSystemTrayMenu sets up the system tray icon and menu
func (a *AppState) setupSystemTrayMenu() {
	// Check if window is still valid
	if a.window == nil {
		return
	}

	desk, ok := a.app.(desktop.App)
	if !ok {
		// System tray not supported on this platform
		return
	}

	// Use BeanieMultiColor icon for system tray
	trayIcon := resourceKrankyBearBeanieMultiColorPng

	// Create menu items
	trayMenu := fyne.NewMenu(appName,
		fyne.NewMenuItem("About", func() {
			a.showAboutDialog()
		}),
		fyne.NewMenuItem("Help", func() {
			a.showHelpDialog()
		}),
		fyne.NewMenuItem("Check for Update", func() {
			a.checkForUpdate()
		}),
		fyne.NewMenuItemSeparator(),
		fyne.NewMenuItem("Show", func() {
			if a.window != nil {
				a.window.Show()
				a.window.RequestFocus()
			}
		}),
		fyne.NewMenuItem("Hide", func() {
			if a.window != nil {
				a.window.Hide()
			}
		}),
		fyne.NewMenuItemSeparator(),
		fyne.NewMenuItem("Quit", func() {
			// Simple approach like Tetris - just quit the app
			// fyne.Do ensures we're on the main thread
			fyne.Do(func() {
				a.closing = true
				a.systemTrayActive = false
				// Close all child windows first
				for _, w := range a.childWindows {
					if w != nil {
						w.Close()
					}
				}
				// Quit the application (cleanup happens automatically)
				a.app.Quit()
			})
		}),
	)

	desk.SetSystemTrayIcon(trayIcon)
	desk.SetSystemTrayMenu(trayMenu)
	// Note: System tray tooltip is set via the icon itself
	a.systemTrayActive = true
}

// setupMenuBar sets up the application menu bar
func (a *AppState) setupMenuBar() {
	if a.window == nil {
		return
	}

	showMenu := fyne.NewMenuItem("Show", func() {
		if a.window != nil {
			a.window.Show()
			a.window.RequestFocus()
		}
	})
	hideMenu := fyne.NewMenuItem("Hide", func() {
		if a.window != nil {
			a.window.Hide()
		}
	})
	aboutMenu := fyne.NewMenuItem("About", func() {
		a.showAboutDialog()
	})
	helpMenu := fyne.NewMenuItem("Help", func() {
		a.showHelpDialog()
	})
	updateMenu := fyne.NewMenuItem("Check for Update", func() {
		a.checkForUpdate()
	})

	mainMenu := fyne.NewMenu(appName,
		showMenu,
		hideMenu,
		fyne.NewMenuItemSeparator(),
		aboutMenu,
		helpMenu,
		updateMenu,
	)

	menu := fyne.NewMainMenu(mainMenu)
	a.window.SetMainMenu(menu)
}

// "Now this is not the end. It is not even the beginning of the end. But it is, perhaps, the end of the beginning." Winston Churchill, November 10, 1942
