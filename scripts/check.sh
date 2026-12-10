#!/bin/sh

exec 2>&1
work=$(mktemp -d) || exit 1
trap 'rm -rf "$work"' 0
trap 'exit 1' HUP INT TERM

status=0
: > "$work/summary"
for command do
	if sh -c "$command" > "$work/output" 2>&1; then
		printf 'PASS %s\n' "$command" >> "$work/summary"
	else
		status=1
		printf '== FAIL %s\n' "$command"
		cat "$work/output"
		if [ -n "$(tail -c 1 "$work/output")" ]; then
			printf '\n'
		fi
		printf 'FAIL %s\n' "$command" >> "$work/summary"
	fi
done
printf 'check summary:\n'
cat "$work/summary"
exit "$status"
