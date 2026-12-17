package main

import (
	"os"

	"github.com/CMLKevin/pigeonmusewatch/internal/wrapper"
)

func main() {
	os.Exit(wrapper.Run(wrapper.DefaultOptions()))
}
