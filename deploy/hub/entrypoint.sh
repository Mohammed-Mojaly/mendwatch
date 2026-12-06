#!/bin/sh
# server: migrate, then serve (one server process only: it holds the agent connections).
# worker: process notification and default queues.
# anything else: passed to the app binary (e.g. key:generate --show).
set -eu
cd /app
case "${1:-server}" in
server)
	./app migrate --force
	exec ./app
	;;
worker)
	exec ./app queue:work --queue notifications,default
	;;
*)
	exec ./app "$@"
	;;
esac
