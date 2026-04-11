module github.com/mattpotter28/felix/edge

go 1.20

require (
	// Porcupine SDK for wake word detection
	github.com/Picovoice/porcupine/binding/go v3.0.0

	// WebSocket client
	github.com/gorilla/websocket v1.5.1

	// Audio capture and playback
	github.com/go-audio/audio v1.0.0
	github.com/go-audio/wav v1.1.0
)
