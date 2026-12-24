#!/bin/sh
# Prints the section of one version from the changelog, without its heading: the text of a release.
#
#   scripts/changelog-section.sh 1.1.0 [CHANGELOG.md]
#
# The version may carry a leading "v". Fails when the changelog has no section "## <version>" or
# the section is empty, so that a release without notes does not go out.
set -eu
version=${1:?usage: changelog-section.sh <version> [file]}
version=${version#v}
file=${2:-CHANGELOG.md}
section=$(awk -v v="$version" '
	/^## / {
		if (found) exit
		if ($2 == v) { found = 1; next }
	}
	found { print }
' "$file" | sed -e :a -e '/./,$!d' -e '/^\n*$/{$d;N;ba' -e '}')
if [ -z "$section" ]; then
	echo "changelog-section: no section for $version in $file" >&2
	exit 1
fi
printf '%s\n' "$section"
