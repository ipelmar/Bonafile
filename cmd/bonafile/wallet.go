package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ipelmar/bonafile/src/chain"
)

func defaultKeystoreDirectory() string {
	if configured := os.Getenv("BONAFILE_KEYSTORE"); configured != "" {
		return configured
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return filepath.Join(".bonafile", "keystore")
	}
	return filepath.Join(base, "bonafile", "keystore")
}

func prepareTransactionSigner(directory, from string, args []string, output io.Writer) (*chain.TransactionSigner, error) {
	if !needsWalletSigner(args) {
		return nil, nil
	}
	entries, err := os.ReadDir(directory)
	if errors.Is(err, os.ErrNotExist) || (err == nil && len(entries) == 0) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	accounts := chain.WalletAccounts(directory)
	selected := ""
	if from == "" && len(accounts) > 0 {
		selected = accounts[0]
	}
	if from != "" {
		for _, account := range accounts {
			if strings.EqualFold(from, account) {
				selected = account
				break
			}
		}
	}
	if selected == "" {
		return nil, nil
	}
	password := os.Getenv("BONAFILE_KEYSTORE_PASSWORD")
	if password == "" {
		password, err = readSecret("Keystore password: ", os.Stdin, output)
		if err != nil {
			return nil, err
		}
	}
	return &chain.TransactionSigner{KeystoreDir: directory, From: selected, Password: password}, nil
}

func needsWalletSigner(args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "create", "publish", "vote", "merge":
		return true
	case "rebase":
		return len(args) > 1 && args[1] == "--publish"
	case "branch":
		return len(args) > 1 && (args[1] == "create" || args[1] == "fork")
	case "distribution":
		return len(args) > 1 && (args[1] == "give" || args[1] == "start" || args[1] == "claim")
	default:
		return false
	}
}

func runWallet(args []string, directory string, stdout, stderr io.Writer) error {
	if len(args) != 1 {
		return errors.New("usage: bonafile wallet <accounts|create|import>")
	}
	style := styleFor(stdout)
	switch args[0] {
	case "accounts":
		accounts := chain.WalletAccounts(directory)
		if len(accounts) == 0 {
			_, err := fmt.Fprintln(stdout, style.muted("No local wallets. Run `bonafile wallet create` or `bonafile wallet import`."))
			return err
		}
		for _, account := range accounts {
			if _, err := fmt.Fprintln(stdout, style.brand(account)); err != nil {
				return err
			}
		}
		return nil
	case "create":
		password, err := walletPassword(stdout)
		if err != nil {
			return err
		}
		address, err := chain.WalletCreate(directory, password)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(stdout, "%s %s\n%s %s\n", style.success("Wallet created"), style.brand(address), style.muted("Encrypted keystore:"), directory)
		return err
	case "import":
		privateKey, err := readWalletSecret("Private key: ", stdout)
		if err != nil {
			return err
		}
		password, err := walletPassword(stdout)
		if err != nil {
			return err
		}
		address, err := chain.WalletImport(directory, privateKey, password)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(stdout, "%s %s\n%s %s\n", style.success("Wallet imported and encrypted"), style.brand(address), style.muted("Keystore:"), directory)
		return err
	default:
		return errors.New("usage: bonafile wallet <accounts|create|import>")
	}
}

func walletPassword(stdout io.Writer) (string, error) {
	password := os.Getenv("BONAFILE_KEYSTORE_PASSWORD")
	if password == "" {
		var err error
		password, err = readWalletSecret("New keystore password: ", stdout)
		if err != nil {
			return "", err
		}
		confirmation, err := readWalletSecret("Confirm password: ", stdout)
		if err != nil {
			return "", err
		}
		if password != confirmation {
			return "", errors.New("passwords do not match")
		}
	}
	if len(password) < 8 {
		return "", errors.New("keystore password must contain at least 8 characters")
	}
	return password, nil
}

func readWalletSecret(prompt string, stdout io.Writer) (string, error) {
	return readSecret(prompt, os.Stdin, stdout)
}
