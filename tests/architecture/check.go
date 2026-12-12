package main

import (
	"bufio"
	"fmt"
	"os"
)

func main() {
	failures := 0
	lines := bufio.NewScanner(os.Stdin)
	for lines.Scan() {
		switch lines.Text() {
		case "ok":
			failures = 0
		case "lost":
			failures++
		default:
			os.Exit(2)
		}
		if failures >= 3 {
			fmt.Println("retry")
		} else {
			fmt.Println("wait")
		}
	}
	if lines.Err() != nil {
		os.Exit(3)
	}
}
