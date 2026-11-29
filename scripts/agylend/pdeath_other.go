//go:build !linux

package main

func armParentDeathSignal(int) error {
	return nil
}
