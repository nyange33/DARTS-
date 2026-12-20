package admincli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/nyange33/darts/internal/auth"
	"github.com/nyange33/darts/internal/config"
	"github.com/nyange33/darts/internal/store"
)

// Run выполняет `admin reset-password`. Пароль читается с терминала или из stdin.
func Run(args []string) int {
	if len(args) != 1 || args[0] != "reset-password" {
		fmt.Fprintln(os.Stderr, "команда: darts admin reset-password")
		return 2
	}
	return ResetFrom(os.Stdin, os.Stdout, int(os.Stdin.Fd()))
}

// ResetFrom читает новый пароль и записывает его в базу.
// fd < 0 или не терминал — одна строка из in, без эха спрашивать нечего.
func ResetFrom(in io.Reader, out io.Writer, fd int) int {
	password, err := ReadPassword(in, out, fd)
	if err != nil {
		fmt.Fprintln(out, err.Error())
		return 1
	}
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		fmt.Fprintln(out, err.Error())
		return 1
	}
	if cfg.Production() && auth.IsPlaceholder(password) {
		fmt.Fprintln(out, "этот пароль — известная заглушка, задайте другой")
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	st, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		fmt.Fprintln(out, config.ConnectionErrorText(err, cfg))
		return 1
	}
	defer st.Close()
	if err := st.SetAdminPassword(ctx, password); err != nil {
		fmt.Fprintln(out, err.Error())
		return 1
	}
	fmt.Fprintln(out, "пароль администратора обновлён, старые входы закрыты")
	return 0
}

func ReadPassword(in io.Reader, out io.Writer, fd int) (string, error) {
	if fd >= 0 && term.IsTerminal(fd) {
		fmt.Fprint(out, "Новый пароль администратора: ")
		first, err := term.ReadPassword(fd)
		fmt.Fprintln(out)
		if err != nil {
			return "", err
		}
		fmt.Fprint(out, "Повторите пароль: ")
		second, err := term.ReadPassword(fd)
		fmt.Fprintln(out)
		if err != nil {
			return "", err
		}
		if string(first) != string(second) {
			return "", errors.New("пароли не совпадают")
		}
		return string(first), nil
	}
	fmt.Fprintln(out, "Новый пароль администратора:")
	sc := bufio.NewScanner(in)
	if !sc.Scan() {
		if err := sc.Err(); err != nil {
			return "", err
		}
		return "", errors.New("пароль не передан")
	}
	return strings.TrimRight(sc.Text(), "\r"), nil
}
