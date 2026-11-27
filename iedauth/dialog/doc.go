/*
Package dialog implements [iedauth.Prompter] using native dialogs, asking the
user for the username, the password, and verification codes of an Industrial
Edge device in separate single-line dialogs. [New] returns the prompter for the
current OS:
  - Linux: zenity, or one of its look-alikes qarma or matedialog, and
    otherwise kdialog. Without any of them, logins fail with [ErrNoDialog].
  - Windows: native Win32 dialogs.
  - macOS: NSAlert dialogs. As AppKit must run on the main thread, importing
    this package locks the main goroutine to the main thread, and logins must
    happen on the main goroutine.
  - other OSes: logins fail with [ErrNoDialog].

Passwords and verification codes never appear on command lines, as dialog
programs return them on their standard output.
*/
package dialog
