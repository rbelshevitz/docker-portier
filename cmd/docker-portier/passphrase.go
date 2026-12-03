package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"golang.org/x/term"
)

func exportPassphrase(opts exportOptions) (string, error) {
	if !opts.Encrypt {
		return "", nil
	}
	return readPassphrase(opts.PassphraseFile, true)
}

func archivePassphrase(path, passphraseFile string) (string, error) {
	if !strings.HasSuffix(strings.ToLower(path), ".age") {
		return "", nil
	}
	return readPassphrase(passphraseFile, false)
}

func readPassphrase(path string, confirm bool) (string, error) {
	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("read passphrase file: %w", err)
		}
		passphrase := strings.TrimSpace(string(data))
		if passphrase == "" {
			return "", errors.New("passphrase file is empty")
		}
		return passphrase, nil
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return "", errors.New("encrypted archive requires --passphrase-file when stdin is not a terminal")
	}
	fmt.Print("Passphrase: ")
	first, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil {
		return "", fmt.Errorf("read passphrase: %w", err)
	}
	if len(first) == 0 {
		return "", errors.New("passphrase must not be empty")
	}
	if confirm {
		fmt.Print("Confirm passphrase: ")
		second, secondErr := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Println()
		if secondErr != nil {
			return "", fmt.Errorf("read passphrase confirmation: %w", secondErr)
		}
		if string(first) != string(second) {
			return "", errors.New("passphrases do not match")
		}
	}
	return string(first), nil
}
