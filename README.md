# pipechat
irc-style chats over ssh!


# what this is
SSH into whatever runs pipechat, and talk to all the other people using it! Works great on school/work computers that have an ssh binary.

**If you don't trust the .exe in the github (which I wouldn't if I were you), run "go build -o pipechat.exe ./src" if you have a Go toolchain installed.**

## connecting to a pipechat server
Pipechat has no auth currently, so just run ssh [preferred username]@[server ip]. Username can be basically anything.

## running it
simply run the .exe file (change port in main.go first, default 2222) and ssh in! test on localhost first plz
