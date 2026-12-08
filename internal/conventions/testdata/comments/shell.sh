#!/bin/sh
# shellcheck source=scripts/lib.sh
# a header the check must catch
echo "not # a comment" 'nor # this' ${#x} $# \# "$(printf '#')"
echo hi # a trailing comment the check must catch
cat <<'TEXT'
# heredoc text is not a comment
TEXT
# shellcheck disable=SC2016 # with a reason
# shellcheck disable=SC2016
# renovate: datasource=github-tags depName=x/y
y="$(grep -c 'a "' f)" # caught after a quote inside a command substitution
x=$'it\'s' # caught after ANSI-C quoting
body='
f x
# caught inside a quoted script
'
