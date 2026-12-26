package main

import "os"

func main() {
	if !ask() {
		os.Exit(1)
	}
}
