package main

import (
	"fmt"
	"log"
	"net/http"
)

func main() {
	fmt.Println("Felix Edge Service v0.3")
	fmt.Println("Wake word detection, audio capture, WebSocket streaming")

	// TODO: Implement Porcupine wake word detection
	// TODO: Implement audio capture and WebSocket client
	// TODO: Implement TTS audio playback

	log.Fatal(http.ListenAndServe(":8001", nil))
}
