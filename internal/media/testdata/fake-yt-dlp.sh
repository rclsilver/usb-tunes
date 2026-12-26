#!/bin/sh
# Stands in for yt-dlp in tests. FAKE_MODE selects the behaviour.
case "$FAKE_MODE" in
search) cat "$(dirname "$0")/search.json" ;;
info) printf '{"id":"-0KvBnIvTFs","title":"Edith Piaf - La vie en rose","channel":"Edith Piaf","duration":188,"thumbnails":[{"url":"https://i.ytimg.com/x.jpg"}]}' ;;
args) printf '%s\n' "$@" ;;
fail)
	echo "$FAKE_STDERR" >&2
	exit 1
	;;
esac
