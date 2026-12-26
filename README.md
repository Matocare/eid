# MatoCare eID

A small program that reads a Belgian eID card for [MatoCare](https://www.matocare.be), on macOS and
Windows. A web page cannot reach a card reader. This program can.

## What it does

1. A MatoCare page opens the program with a link: `matocare-eid:read?h=<app|dev>&k=<key>`. The key
   works for one read and for a few minutes.
2. The program asks the MatoCare server which practice wants the read.
3. The first time, it asks you whether that practice may read cards on this computer.
4. It waits for a card reader and a card.
5. It reads six files that need no PIN: the identity, the address, the signature of each, the photo
   and the certificate of the National Register.
6. It sends them to the server and stops. The server checks the signatures.

## What it does not do

- It talks to `https://app.matocare.be` and `https://dev.matocare.be` only. The link chooses one of
  the two and can never give another address.
- It asks for no PIN and uses none.
- It reads no name, number or other field in the files. It sends them as they are.
- It keeps no card data: not on the disk, not in a log, not in an error text. It has no log.
- It opens no port and does not stay at work: a link starts it, and it stops after each read.
- It does not update itself.

On the computer it keeps two small files: `allowed.json`, with the ids of the practices that you
allowed, and `newest-read`, with a random mark, so that a new link ends an older read. They are in
`~/Library/Application Support/MatoCare eID` on macOS and in `%LocalAppData%\MatoCare eID` on
Windows.

The program overwrites the key and the card's files in memory after use. This lowers the risk that
something stays behind. It does not remove the risk: Go, its HTTPS code and the operating system
make copies that a program cannot reach.

## Install

There is no signed version yet. macOS and Windows warn about a program without a known signature.

### macOS 13 or newer

1. Unpack the zip and move **MatoCare eID** to the **Applications** folder.
2. Open it. macOS says that it cannot check the app. Close that window.
3. Open **System Settings**, then **Privacy & Security**. Scroll down to **Security**.
4. Click **Open Anyway** next to MatoCare eID. The button is there for about an hour after step 2.
5. Confirm, and enter your password.
6. The app says that it is installed. Now links from MatoCare open it.

When you open it from another folder, the app asks you to move it first.

To remove it, move the app to the Trash.

### Windows 10 or newer

Start the `.exe` once. It copies itself to `%LocalAppData%\Programs\MatoCare eID` and registers the
link for you only, without an administrator. Remove it in the list of installed apps, or with
`matocare-eid.exe -uninstall`. `-install` installs it without a window.

## When a card is not read

On macOS a check in the terminal reads the card in the reader five times, as a real read does, and
shows for each step its time and the code that it gave. It takes about a minute and a half. It
contacts no server, and it shows and keeps nothing of the card. With `-no-reset` after `-check` it
does the same without the new starts that the program gives a silent card. Windows does not have
this check yet.

```sh
"/Applications/MatoCare eID.app/Contents/MacOS/matocare-eid" -check
```

## Build and check

You need [Go](https://go.dev/dl/), in the version that `go.mod` names.

```sh
go vet ./...
go test -race ./...            # with a made-up reader and card, on every system
./scripts/build-macos.sh       # on a Mac with Xcode's command-line tools
./scripts/check-macos.sh       # the signature, and a start through a bad link
./scripts/build-windows.sh     # on every system
./scripts/check-windows.ps1    # on Windows: installs, starts and removes the program
```

The results are in `dist/`. On Linux the program builds for its tests only: it has no windows and no
card reader there.

The code, from the outside to the inside:

| Directory          | What                                           |
| ------------------ | ---------------------------------------------- |
| `cmd/matocare-eid` | The start on each system                       |
| `internal/app`     | One read, from the link to the end             |
| `internal/link`    | The check of the link, and the two addresses   |
| `internal/server`  | The requests to the server                     |
| `internal/card`    | The commands to the card                       |
| `internal/check`   | The check in the terminal                      |
| `internal/pcsc`    | The smart-card service of the operating system |
| `internal/ui`      | The windows and their texts                    |
| `internal/local`   | The two small files                            |
| `internal/install` | The installation on Windows                    |

## Dependencies

The program uses Go's standard library (BSD 3-Clause) and no other module.

| What                                                                | Licence      | Where                                             |
| ------------------------------------------------------------------- | ------------ | ------------------------------------------------- |
| [ebfe/scard](https://github.com/ebfe/scard)                         | BSD 2-Clause | A changed part of it is in `internal/pcsc`        |
| [go-winres](https://github.com/tc-hib/go-winres)                    | 0BSD         | Only to build: the icon and version of the `.exe` |
| [govulncheck](https://pkg.go.dev/golang.org/x/vuln/cmd/govulncheck) | BSD 3-Clause | Only to check: known faults                       |

We read the government's own programs to learn how the card works. See [NOTICE](NOTICE).

## Known limits

- On macOS and Windows the program does not use the proxy of the system settings. It uses the proxy
  in the variable `HTTPS_PROXY`. The certificates of the operating system count, also those that
  your organisation added.
- Other programs of the same user can see the link, and so the key, while the program starts. The
  key works once, for one read, and gives no access to a record.

## Faults and licence

Report a security fault in private: see [SECURITY.md](SECURITY.md).

[MIT](LICENSE). The name MatoCare and the logo are not part of the licence.
