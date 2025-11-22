# KrankyBear Breakout

A classic Breakout-style game built with Go and the Fyne GUI library. Break bricks with a bouncing ball, progress through levels, and compete for high scores!

## Features

- **Classic Breakout Gameplay**: Break bricks with a bouncing ball
- **Multiple Difficulty Levels**: Easy (8 lives), Medium (5 lives), Normal (3 lives)
- **Progressive Levels**: Each level adds more bricks, narrower paddle, and faster ball
- **High Score Tracking**: Save your best scores with level and lives information
- **Sound Effects**: Optional sound effects for level completion and game over
- **Multiple Input Methods**: Use arrow keys or mouse/trackpad to control the paddle
- **Boss Key**: Press F12 to instantly pause and hide the game window
- **System Tray Support**: Runs in the system tray with full menu access
- **Cross-Platform**: Works on macOS, Windows, and Linux


## Controls

- **Arrow Keys or Mouse/Trackpad**: Move paddle left and right
- **P or Space**: Pause/Resume game
- **Z**: Cheat code - Add extra life (deducts 100 points)
- **F12**: Boss key - Pause game and hide window instantly

## Dependencies

- [Fyne](https://fyne.io/) v2.6.3 - Cross-platform GUI toolkit
- [go-update-checker](https://github.com/amarillier/go-update-checker) - Update checking
- [gopxl/beep](https://github.com/gopxl/beep) - Sound effects
- Go standard library

## License

This project is provided as-is, free for personal, educational and commercial use, under GNU GPL-3.0

## Contributing

Contributions are welcome! Please feel free to submit issues or pull requests.

## Author

Allan Marillier

## Acknowledgments

- Built with [Fyne](https://fyne.io/) - An easy-to-use GUI toolkit for Go
- Classic Breakout gameplay inspired by the original arcade game
