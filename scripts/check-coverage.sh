#!/usr/bin/env bash
set -euo pipefail

profile=${1:?Usage: check-coverage.sh PROFILE [MIN_PERCENT]}
minimum=${2:-60}

awk -v minimum="$minimum" '
    NR == 1 && $0 !~ /^mode: (set|count|atomic)$/ {
        invalid = 1
        exit
    }
    NR == 1 { next }
    $1 ~ /\/(internal\/gen|mocks)\// ||
        $1 ~ /(_easyjson|[.]pb|_mock)[.]go:/ ||
        $1 ~ /\/mock_[^/]*[.]go:/ { next }
    NF != 3 || $2 !~ /^[0-9]+$/ || $3 !~ /^[0-9]+$/ {
        invalid = 1
        exit
    }
    {
        statements[$1] = $2
        if ($3 > 0) hit[$1] = 1
    }
    END {
        for (block in statements) {
            total += statements[block]
            if (hit[block]) covered += statements[block]
        }
        if (invalid || total == 0) {
            print "Coverage profile is invalid or has no handwritten Go code." > "/dev/stderr"
            exit 1
        }

        printf "Go statement coverage: %.2f%% (%d/%d), minimum %s%%\n", 100 * covered / total, covered, total, minimum
        if (100 * covered < minimum * total) exit 1
    }
' "$profile"
