// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package keychain

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/godbus/dbus/v5"

	"github.com/siemens/cshargextcap/iedauth"
)

// Names of the Secret Service API, see
// https://specifications.freedesktop.org/secret-service-spec/latest/.
const (
	secretsName     = "org.freedesktop.secrets"
	secretsPath     = dbus.ObjectPath("/org/freedesktop/secrets")
	serviceIface    = "org.freedesktop.Secret.Service"
	collectionIface = "org.freedesktop.Secret.Collection"
	itemIface       = "org.freedesktop.Secret.Item"
	promptIface     = "org.freedesktop.Secret.Prompt"

	// noPrompt is the prompt path returned by methods that don't need to ask
	// the user.
	noPrompt = dbus.ObjectPath("/")
	// contentType of the stored secrets, which are opaque to the store.
	contentType = "application/octet-stream"
)

// errDismissed reports that the user dismissed a keyring prompt, such as for
// unlocking the keyring.
var errDismissed = errors.New("keyring prompt dismissed")

// secret is the Secret Service API's “Secret” struct transferring a secret.
type secret struct {
	// Session is the Secret Service session the secret is transferred in.
	Session dbus.ObjectPath
	// Parameters of the transfer algorithm; none for the “plain” algorithm.
	Parameters []byte
	// Value is the secret itself.
	Value       []byte
	ContentType string
}

// secretService stores secrets using the Secret Service API of the desktop's
// keyring, such as GNOME Keyring or KDE Wallet, on the D-Bus session bus.
//
// Each Get, Set, and Delete uses its own D-Bus connection, closing it before
// returning. This keeps secretService stateless, and thus safe for concurrent
// use. As an extcap plugin process only needs a few stored logins, the extra
// connections don't matter.
type secretService struct {
	// address of the D-Bus session bus; empty for the user's session bus.
	address string
}

var _ iedauth.Store = (*secretService)(nil)

// New returns the Secret Service of the user's desktop as a store.
func New() iedauth.Store { return &secretService{} }

// Get returns the secret stored under key in any keyring, asking the user to
// unlock the keyring if necessary.
func (s *secretService) Get(ctx context.Context, key string) ([]byte, error) {
	var value []byte
	err := s.do(ctx, func(sess *secretSession) error {
		items, err := sess.items(ctx, key)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			return iedauth.ErrNotFound
		}
		var sec secret
		if err := sess.conn.Object(secretsName, items[0]).
			CallWithContext(ctx, itemIface+".GetSecret", 0, sess.path).
			Store(&sec); err != nil {
			return err
		}
		value = sec.Value
		return nil
	})
	return value, err
}

// Set stores secret under key in the default keyring, replacing any secret
// stored before, and asking the user to unlock the keyring if necessary.
func (s *secretService) Set(ctx context.Context, key string, value []byte) error {
	return s.do(ctx, func(sess *secretSession) error {
		var collection dbus.ObjectPath
		if err := sess.service().
			CallWithContext(ctx, serviceIface+".ReadAlias", 0, "default").
			Store(&collection); err != nil {
			return err
		}
		if collection == noPrompt {
			return errors.New("no default keyring")
		}
		unlocked, err := sess.unlock(ctx, []dbus.ObjectPath{collection})
		if err != nil {
			return err
		}
		if !slices.Contains(unlocked, collection) {
			return fmt.Errorf("keyring %s still locked", collection)
		}
		properties := map[string]dbus.Variant{
			itemIface + ".Label":      dbus.MakeVariant(label(key)),
			itemIface + ".Attributes": dbus.MakeVariant(attributes(key)),
		}
		var item, prompt dbus.ObjectPath
		if err := sess.conn.Object(secretsName, collection).
			CallWithContext(ctx, collectionIface+".CreateItem", 0,
				properties, secret{Session: sess.path, Parameters: []byte{}, Value: value, ContentType: contentType},
				true). // replace an existing item with the same attributes
			Store(&item, &prompt); err != nil {
			return err
		}
		_, err = sess.prompt(ctx, prompt)
		return err
	})
}

// Delete removes the secrets stored under key from all keyrings, asking the
// user to unlock the keyring if necessary.
func (s *secretService) Delete(ctx context.Context, key string) error {
	return s.do(ctx, func(sess *secretSession) error {
		items, err := sess.items(ctx, key)
		if err != nil {
			return err
		}
		for _, item := range items {
			var prompt dbus.ObjectPath
			if err := sess.conn.Object(secretsName, item).
				CallWithContext(ctx, itemIface+".Delete", 0).
				Store(&prompt); err != nil {
				return err
			}
			if _, err := sess.prompt(ctx, prompt); err != nil {
				return err
			}
		}
		return nil
	})
}

// attributes returns the item attributes identifying the item storing the
// secret for key.
func attributes(key string) map[string]string {
	return map[string]string{"service": service, "account": key}
}

// do runs fn in a new Secret Service session on a new connection to the
// session bus, closing both afterwards.
//
// When ctx gets done, the connection gets closed right away, ending any
// prompt shown on behalf of this session, such as for unlocking the keyring.
// do then returns ctx's error instead of fn's error from the closed
// connection.
func (s *secretService) do(ctx context.Context, fn func(sess *secretSession) error) error {
	conn, err := s.connect(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("cannot connect to D-Bus session bus: %w", err)
	}
	defer func() { _ = conn.Close() }()
	// The secrets get transferred unencrypted (“plain”) over the session bus,
	// which only the user and root can access, as other Secret Service
	// clients do too.
	var output dbus.Variant
	var path dbus.ObjectPath
	if err := conn.Object(secretsName, secretsPath).
		CallWithContext(ctx, serviceIface+".OpenSession", 0, "plain", dbus.MakeVariant("")).
		Store(&output, &path); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("cannot open Secret Service session: %w", err)
	}
	err = fn(&secretSession{conn: conn, path: path})
	if err != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

// connect returns a new connection to the session bus that gets closed when
// ctx gets done. Unlike [dbus.ConnectSessionBus], connect never launches a new
// session bus when there is none, such as in a remote shell.
func (s *secretService) connect(ctx context.Context) (*dbus.Conn, error) {
	var conn *dbus.Conn
	var err error
	if s.address == "" {
		conn, err = dbus.SessionBusPrivateNoAutoStartup(dbus.WithContext(ctx))
	} else {
		conn, err = dbus.Dial(s.address, dbus.WithContext(ctx))
	}
	if err != nil {
		return nil, err
	}
	if err := conn.Auth(nil); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if err := conn.Hello(); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}

// secretSession is an open Secret Service session.
type secretSession struct {
	conn *dbus.Conn
	// path of the Secret Service session object, for transferring secrets.
	path dbus.ObjectPath
}

// service returns the Secret Service object.
func (sess *secretSession) service() dbus.BusObject {
	return sess.conn.Object(secretsName, secretsPath)
}

// items returns the items storing the secret for key, unlocking any locked
// ones first.
func (sess *secretSession) items(ctx context.Context, key string) ([]dbus.ObjectPath, error) {
	unlocked, locked, err := sess.search(ctx, key)
	if err != nil || len(locked) == 0 {
		return unlocked, err
	}
	if _, err := sess.unlock(ctx, locked); err != nil {
		return nil, err
	}
	// Searching again instead of relying on the unlock results, as Secret
	// Service implementations may report the unlocked keyrings instead of the
	// items.
	unlocked, _, err = sess.search(ctx, key)
	return unlocked, err
}

// search returns the unlocked and locked items storing the secret for key.
func (sess *secretSession) search(ctx context.Context, key string) (unlocked, locked []dbus.ObjectPath, err error) {
	err = sess.service().
		CallWithContext(ctx, serviceIface+".SearchItems", 0, attributes(key)).
		Store(&unlocked, &locked)
	return unlocked, locked, err
}

// unlock unlocks the specified keyrings or items, asking the user if
// necessary, and returns the unlocked objects.
func (sess *secretSession) unlock(ctx context.Context, objects []dbus.ObjectPath) ([]dbus.ObjectPath, error) {
	var unlocked []dbus.ObjectPath
	var prompt dbus.ObjectPath
	if err := sess.service().
		CallWithContext(ctx, serviceIface+".Unlock", 0, objects).
		Store(&unlocked, &prompt); err != nil {
		return nil, err
	}
	result, err := sess.prompt(ctx, prompt)
	if err != nil {
		return nil, err
	}
	if prompted, ok := result.Value().([]dbus.ObjectPath); ok {
		unlocked = append(unlocked, prompted...)
	}
	return unlocked, nil
}

// prompt shows the Secret Service prompt at path, such as for unlocking a
// keyring, and waits for the user to complete it, returning the prompt's
// result. Without a prompt, prompt returns immediately. If the user dismisses
// the prompt, prompt returns errDismissed.
//
// When ctx gets done, prompt returns ctx's error, and closing the connection
// ends the prompt (see [secretService.do]). prompt never calls the prompt's
// Dismiss method, as dismissing a pending unlock prompt aborts GNOME Keyring
// 48 and later with the failed assertion “!self->current” in
// perform_next_unlock (reproduced with GNOME Keyring 50.0), see
// https://bugs.launchpad.net/bugs/2106191. In contrast, GNOME Keyring
// survives clients closing their connections while prompting.
func (sess *secretSession) prompt(ctx context.Context, path dbus.ObjectPath) (dbus.Variant, error) {
	if path == noPrompt {
		return dbus.Variant{}, nil
	}
	// Subscribe before showing the prompt, so we can't miss its completion.
	if err := sess.conn.AddMatchSignalContext(ctx,
		dbus.WithMatchObjectPath(path),
		dbus.WithMatchInterface(promptIface),
		dbus.WithMatchMember("Completed")); err != nil {
		return dbus.Variant{}, err
	}
	signals := make(chan *dbus.Signal, 1)
	sess.conn.Signal(signals)
	defer sess.conn.RemoveSignal(signals)
	// No parent window, as the extcap plugin has none.
	if err := sess.conn.Object(secretsName, path).
		CallWithContext(ctx, promptIface+".Prompt", 0, "").Err; err != nil {
		return dbus.Variant{}, err
	}
	for {
		select {
		case sig, ok := <-signals:
			if !ok {
				return dbus.Variant{}, errors.New("D-Bus connection closed while prompting")
			}
			if sig.Path != path || sig.Name != promptIface+".Completed" {
				continue
			}
			var dismissed bool
			var result dbus.Variant
			if err := dbus.Store(sig.Body, &dismissed, &result); err != nil {
				return dbus.Variant{}, err
			}
			if dismissed {
				return dbus.Variant{}, errDismissed
			}
			return result, nil
		case <-ctx.Done():
			// Don't dismiss the prompt, as this would abort GNOME Keyring,
			// see above; closing the connection ends the prompt instead.
			return dbus.Variant{}, ctx.Err()
		}
	}
}
