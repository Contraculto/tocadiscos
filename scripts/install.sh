#!/usr/bin/env bash
# Install a freshly built tocadiscos, desktop entry, icon and licenses.
# PREFIX defaults to ~/.local; DESTDIR stages files for packagers.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

prefix="${PREFIX:-${HOME}/.local}"
destdir="${DESTDIR:-}"
bin_dir="${destdir}${prefix}/bin"
apps_dir="${destdir}${prefix}/share/applications"
icon_dir="${destdir}${prefix}/share/icons/hicolor/scalable/apps"
license_dir="${destdir}${prefix}/share/licenses/tocadiscos"
desktop="com.contraculto.tocadiscos.desktop"

if [[ "${1:-}" == "--uninstall" ]]; then
    echo "step: uninstall tocadiscos from ${prefix}"
    rm -f "${bin_dir}/tocadiscos" "${apps_dir}/${desktop}" "${apps_dir}/tocadiscos.desktop" "${icon_dir}/tocadiscos.svg"
    rm -rf "${license_dir}"
    if [[ -z "$destdir" ]] && command -v update-desktop-database >/dev/null 2>&1; then
        update-desktop-database "${apps_dir}" >/dev/null 2>&1 || true
    fi
    echo "verdict: removed tocadiscos files from ${prefix} (library database and settings kept)"
    exit 0
fi

[[ $# -eq 0 ]] || { echo "usage: $0 [--uninstall] (optional env: PREFIX, DESTDIR)" >&2; echo "verdict: usage error" >&2; exit 2; }

echo "step: build tocadiscos"
./scripts/build.sh

echo "step: install files under ${prefix}"
install -Dm755 bin/tocadiscos "${bin_dir}/tocadiscos"
install -Dm644 internal/ui/icon.svg "${icon_dir}/tocadiscos.svg"
install -Dm644 "packaging/${desktop}" "${apps_dir}/${desktop}"
install -Dm644 LICENSE "${license_dir}/LICENSE"
install -Dm644 THIRD_PARTY_LICENSES.txt "${license_dir}/THIRD_PARTY_LICENSES.txt"
for lic in internal/ui/fonts/OFL-*.txt; do
    install -Dm644 "$lic" "${license_dir}/$(basename "$lic")"
done
rm -f "${apps_dir}/tocadiscos.desktop"
sed -i "s|^Exec=.*|Exec=${prefix}/bin/tocadiscos|" "${apps_dir}/${desktop}"
if [[ -z "$destdir" ]] && command -v update-desktop-database >/dev/null 2>&1; then
    update-desktop-database "${apps_dir}" >/dev/null 2>&1 || true
fi
echo "ok installed ${bin_dir}/tocadiscos, launcher, icon and licenses"
echo "verdict: installed tocadiscos under ${prefix}"
