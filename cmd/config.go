package cmd

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/am3thyzt/gh-actions-cost/internal/config"
)

// Setting keys.
const (
	keyLang   = "lang"
	keyBudget = "budget"
)

func newConfigCmd(e env) *cobra.Command {
	c := &cobra.Command{
		Use:   "config",
		Short: "Manage local settings",
		Long: `Manage optional local settings in gh-actions-cost/config.json under your
user configuration directory. Only these commands write the file.

Keys:
  lang     interface language, en or ja (shared by all accounts)
  budget   local monthly target in USD for the active GitHub host and user

Explicit flags override saved values for one run. Exports ignore saved
budgets. The budget is a local comparison only; it does not change or read
GitHub budgets. No credentials or usage reports are stored.`,
		Args: noArgs,
		RunE: func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	c.AddCommand(
		&cobra.Command{
			Use:     "set KEY VALUE",
			Short:   "Save a setting",
			Example: "  gh actions-cost config set lang ja\n  gh actions-cost config set budget 25.50",
			Args:    exactArgs(2),
			RunE: func(c *cobra.Command, args []string) error {
				return configSet(c.Context(), e, args[0], args[1])
			},
		},
		&cobra.Command{
			Use:   "get KEY",
			Short: "Print a saved setting",
			Args:  exactArgs(1),
			RunE: func(c *cobra.Command, args []string) error {
				return configGet(c.Context(), e, args[0])
			},
		},
		&cobra.Command{
			Use:   "list",
			Short: "Print the language and the active account's budget",
			Args:  noArgs,
			RunE: func(c *cobra.Command, _ []string) error {
				return configList(c.Context(), e)
			},
		},
		&cobra.Command{
			Use:   "unset KEY",
			Short: "Remove the language or the active account's budget",
			Args:  exactArgs(1),
			RunE: func(c *cobra.Command, args []string) error {
				return configUnset(c.Context(), e, args[0])
			},
		},
		&cobra.Command{
			Use:   "path",
			Short: "Print the settings file path",
			Args:  noArgs,
			RunE: func(c *cobra.Command, _ []string) error {
				path, err := e.configPath()
				if err != nil {
					return err
				}
				fmt.Fprintln(e.stdout, path)
				return nil
			},
		},
		&cobra.Command{
			Use:   "reset",
			Short: "Delete all saved settings, including every account's budget",
			Long: `Delete the settings file. This clears the language and the budgets of all
accounts and hosts, not only the active one. Run it before uninstalling to
remove saved settings.`,
			Args: noArgs,
			RunE: func(c *cobra.Command, _ []string) error {
				path, err := e.configPath()
				if err != nil {
					return err
				}
				removed, err := config.Store{Path: path}.Reset()
				if err != nil {
					return err
				}
				if removed {
					fmt.Fprintf(e.stderr, "Removed %s\n", path)
				} else {
					fmt.Fprintf(e.stderr, "No settings file at %s\n", path)
				}
				return nil
			},
		},
	)
	return c
}

func exactArgs(n int) cobra.PositionalArgs {
	return func(c *cobra.Command, args []string) error {
		if len(args) != n {
			return usageErrorf("%q needs %d argument(s), got %d", c.CommandPath(), n, len(args))
		}
		return nil
	}
}

func checkKey(key string) error {
	if key != keyLang && key != keyBudget {
		return usageErrorf("unknown key %q: use lang or budget", key)
	}
	return nil
}

func store(e env) (config.Store, error) {
	path, err := e.configPath()
	if err != nil {
		return config.Store{}, err
	}
	return config.Store{Path: path}, nil
}

// activeAccount looks up the GitHub CLI account that budgets belong to.
func activeAccount(ctx context.Context, e env) (config.Account, error) {
	client, err := e.newClient()
	if err != nil {
		return config.Account{}, err
	}
	a, err := client.Account(ctx)
	if err != nil {
		return config.Account{}, err
	}
	return config.Account{Host: a.Host, UserID: a.ID}, nil
}

func configSet(ctx context.Context, e env, key, value string) error {
	if err := checkKey(key); err != nil {
		return err
	}
	st, err := store(e)
	if err != nil {
		return err
	}
	if key == keyLang {
		if _, err := config.ParseLang(value); err != nil {
			return usageError{err}
		}
		return st.Update(func(s *config.Settings) error { return s.SetLang(value) })
	}
	usd, err := config.ParseBudget(value)
	if err != nil {
		return usageError{err}
	}
	// Check the file before the identity request.
	if _, err := st.Load(); err != nil {
		return err
	}
	a, err := activeAccount(ctx, e)
	if err != nil {
		return err
	}
	return st.Update(func(s *config.Settings) error { return s.SetBudget(a, usd) })
}

// errNotSet reports a missing setting, so get exits nonzero.
var errNotSet = errors.New("not set")

func configGet(ctx context.Context, e env, key string) error {
	if err := checkKey(key); err != nil {
		return err
	}
	st, err := store(e)
	if err != nil {
		return err
	}
	s, err := st.Load()
	if err != nil {
		return err
	}
	if key == keyLang {
		l, ok := s.Lang()
		if !ok {
			return fmt.Errorf("lang is %w (default %s)", errNotSet, config.DefaultLang)
		}
		fmt.Fprintln(e.stdout, l)
		return nil
	}
	if !s.HasBudgets() {
		return fmt.Errorf("budget is %w for this account", errNotSet)
	}
	a, err := activeAccount(ctx, e)
	if err != nil {
		return err
	}
	d, ok := s.Budget(a)
	if !ok {
		return fmt.Errorf("budget is %w for this account", errNotSet)
	}
	fmt.Fprintln(e.stdout, d.String())
	return nil
}

func configList(ctx context.Context, e env) error {
	st, err := store(e)
	if err != nil {
		return err
	}
	s, err := st.Load()
	if err != nil {
		return err
	}
	if l, ok := s.Lang(); ok {
		fmt.Fprintf(e.stdout, "%s=%s\n", keyLang, l)
	}
	if !s.HasBudgets() {
		return nil
	}
	a, err := activeAccount(ctx, e)
	if err != nil {
		return err
	}
	if d, ok := s.Budget(a); ok {
		fmt.Fprintf(e.stdout, "%s=%s\n", keyBudget, d.String())
	}
	return nil
}

func configUnset(ctx context.Context, e env, key string) error {
	if err := checkKey(key); err != nil {
		return err
	}
	st, err := store(e)
	if err != nil {
		return err
	}
	if key == keyLang {
		return st.Update(func(s *config.Settings) error {
			s.UnsetLang()
			return nil
		})
	}
	s, err := st.Load()
	if err != nil {
		return err
	}
	if !s.HasBudgets() {
		return nil
	}
	a, err := activeAccount(ctx, e)
	if err != nil {
		return err
	}
	return st.Update(func(s *config.Settings) error { return s.UnsetBudget(a) })
}
