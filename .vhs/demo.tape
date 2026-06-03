# VHS tape for tomba-tech demo GIF
# Prereq (export creds in your shell first):
#   set -a; source ../../.env; set +a
# Render from the repo root:
#   vhs .vhs/demo.tape
# Output: docs/demo.gif

Output docs/demo.gif

Set Shell "bash"
Set FontSize 16
Set Width 1280
Set Height 760
Set Padding 24
Set Theme "Catppuccin Mocha"
Set TypingSpeed 20ms

# Hidden setup — load creds into this shell
Hide
Type 'set -a; . ../../.env; set +a; clear'
Enter
Sleep 300ms
Show

# Tomba Technology Finder — one HTTP call:
Type 'curl -sG https://api.tomba.io/v1/technology --data-urlencode domain=stripe.com -H "X-Tomba-Key: $TOMBA_KEY" -H "X-Tomba-Secret: $TOMBA_SECRET" | jq "[.data[] | {name, category: .categories[0].name}] | .[:8]"'
Enter
Sleep 10s
