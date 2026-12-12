package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/nowen-reader/nowen-reader/internal/config"
	"github.com/nowen-reader/nowen-reader/internal/store"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/term"
)

func resetAdminPassword(args []string) error {
	flags := flag.NewFlagSet("reset-admin-password", flag.ContinueOnError)
	dbPath := flags.String("db", config.DatabaseURL(), "path to the existing NowenReader database")
	username := flags.String("username", "", "administrator username (optional if there is only one administrator)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 || *dbPath == "" {
		return errors.New("usage: nowen-reader reset-admin-password [--username NAME] [--db PATH]")
	}

	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return errors.New("password recovery requires an interactive terminal")
	}
	fmt.Fprintf(os.Stderr, "Database: %q\nNew password: ", *dbPath)
	password, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return fmt.Errorf("read password: %w", err)
	}
	defer clear(password)
	if len(password) < 6 || len(password) > 72 {
		return errors.New("password must be 6 to 72 bytes")
	}
	fmt.Fprint(os.Stderr, "Confirm new password: ")
	confirmation, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return fmt.Errorf("read password confirmation: %w", err)
	}
	defer clear(confirmation)
	if !bytes.Equal(password, confirmation) {
		return errors.New("passwords do not match")
	}

	hash, err := bcrypt.GenerateFromPassword(password, bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	admin, err := store.ResetLocalAdminPassword(*dbPath, *username, string(hash))
	if err != nil {
		return err
	}
	fmt.Printf("Password updated for administrator %q. Existing sign-in sessions were revoked.\n", admin)
	return nil
}
