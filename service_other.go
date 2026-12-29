//go:build !windows

package main

import "context"

func service() { run(context.Background()) }
