#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 airchain contributors
# SPDX-License-Identifier: Apache-2.0
#
# Checks one reference node image: the licence material under
# /usr/share/licenses, the copyright file of every Debian package, that
# libnvnmos.so loads Avahi as a shared library and holds none of its code,
# and that the image's programs start.
#
#   docker/check-image.sh airchain-test-pattern:dev test-pattern
#
# It needs docker and nothing else; every check runs inside the image. It
# runs all the checks, prints one line for each, and exits 1 when one fails.

set -u

if [ $# -ne 2 ]; then
    echo "usage: $0 <image> <test-pattern|file-loop|file-playlist|file-record>" >&2
    exit 2
fi
image=$1
target=$2
case $target in
    test-pattern | file-loop | file-playlist | file-record) ;;
    *) echo "$0: unknown target $target" >&2; exit 2 ;;
esac

failures=0
container=check-image-$$

cleanup() {
    docker rm -f "$container" >/dev/null 2>&1 || true
}
trap cleanup EXIT

# check <description> <shell script run in the image>: the check passes when
# the script exits 0. Its output is shown when it fails.
check() {
    local output
    if output=$(docker run --rm --entrypoint /bin/sh "$image" -c "$2" 2>&1); then
        echo "ok    $1"
    else
        echo "FAIL  $1"
        printf '%s\n' "$output" | tail -n 20 | sed 's/^/      /'
        failures=$((failures + 1))
    fi
}

if ! docker image inspect "$image" >/dev/null 2>&1; then
    echo "$0: no image $image; build it first (docker/README.md)" >&2
    exit 2
fi
echo "Checking $image ($target)"

L=/usr/share/licenses
INDEX=$L/THIRD-PARTY-NOTICES.txt

# --- Licence material --------------------------------------------------

check "the notices index $INDEX" "test -s $INDEX"

for group in airchain mxl nvnmos vcpkg conan cargo rust go; do
    check "licence texts in $L/$group/" \
        "test -n \"\$(find $L/$group -type f 2>/dev/null | head -n 1)\""
done

check "airchain's licence is the Apache-2.0 text" \
    "cmp $L/airchain/LICENSE /usr/share/common-licenses/Apache-2.0"

for section in "Upstream projects" "vcpkg ports" "Conan packages" "Rust crates" \
    "Language runtimes" "Components under the LGPL or the GPL"; do
    check "the index has the section \"$section\"" "grep -q '^== $section' $INDEX"
done

for group in vcpkg conan cargo; do
    check "the index lists $group components with their texts" \
        "grep -q 'Texts: *$L/$group/' $INDEX"
done

check "every directory the index names under Texts: exists and holds files" "
    test -s $INDEX || exit 1
    missing=\$(grep -o 'Texts: *[^ ]*' $INDEX | sed 's/^Texts: *//' | while read -r dir; do
        [ -n \"\$(find \"\$dir\" -type f 2>/dev/null | head -n 1)\" ] || echo \"\$dir\"
    done)
    [ -z \"\$missing\" ] || { echo \"missing: \$missing\"; exit 1; }"

check "every component in the index has licence texts" \
    "test -s $INDEX && ! grep -q 'Its package carries no licence file' $INDEX"

for component in nmos-cpp boost cpprestsdk openssl avahi dbus glib; do
    check "Conan package $component: licence texts and an index entry" \
        "test -d $L/conan/$component && grep -q '^$component ' $INDEX"
done

check "the LGPL and GPL section covers Avahi and GLib" "
    sed -n '/^== Components under the LGPL or the GPL/,\$p' $INDEX > /tmp/gpl
    grep -q '^avahi ' /tmp/gpl && grep -q '^glib ' /tmp/gpl"

check "the index names Avahi's own libraries as the files of Avahi, and not libnvnmos" "
    files=\$(sed -n '/^avahi /,/^ *Linked:/p' $INDEX | sed -n '/^ *In:/,/^ *Linked:/p' | sed '\$d')
    for name in libdns_sd.so.1 libavahi-client.so.3 libavahi-common.so.3; do
        file=\$(printf '%s\n' \"\$files\" | grep -o \"/[^ ,]*/\$name\") && test -s \"\$file\" ||
            { echo \"\$name: not named, or not in the image\"; exit 1; }
    done
    ! printf '%s\n' \"\$files\" | grep libnvnmos"

for file in '/usr/lib/libmxl.so*' /usr/bin/mxl-info /usr/lib/gstreamer-1.0/libgstmxl.so \
    '/usr/lib/libnvnmos.so*' /usr/local/bin/nvnmosd /usr/lib/gstreamer-1.0/libgstnmos.so \
    /usr/local/bin/settings-wrapper; do
    check "the index names $file, and the image has it" \
        "ls $file >/dev/null && grep -qF '$file' $INDEX"
done

# --- Debian packages ---------------------------------------------------

check "every Debian package has /usr/share/doc/<package>/copyright" "
    missing=\$(dpkg-query -W -f '\${Package}\n' | while read -r package; do
        [ -s /usr/share/doc/\$package/copyright ] || echo \"\$package\"
    done)
    [ -z \"\$missing\" ] || { echo \"no copyright file: \$missing\"; exit 1; }"

# The packages the Dockerfile installs, and the libraries of x264, libav and
# Avahi.
packages="gstreamer1.0-tools gstreamer1.0-plugins-base gstreamer1.0-plugins-good"
packages="$packages gstreamer1.0-plugins-bad gstreamer1.0-plugins-ugly gstreamer1.0-libav"
packages="$packages dumb-init libx264-[0-9]* libavcodec[0-9]* libavformat[0-9]*"
packages="$packages libavahi-compat-libdnssd1 libavahi-client3 libavahi-common3"
case $target in file-loop | file-playlist) packages="$packages python3 python3-gi" ;; esac
set -f # the patterns are for dpkg-query, not for the shell
for package in $packages; do
    check "Debian package $package is installed, with its copyright file" "
        found=\$(dpkg-query -W -f '\${Status} \${Package}\n' '$package' 2>/dev/null |
            awk '\$3 == \"installed\" { print \$4 }')
        [ -n \"\$found\" ] || { echo 'not installed'; exit 1; }
        for name in \$found; do test -s /usr/share/doc/\$name/copyright || exit 1; done"
done
set +f

# --- Avahi -------------------------------------------------------------

check "libnvnmos.so loads Avahi's shared libraries, with every symbol resolved" "
    libraries=\$(ldd -r /usr/lib/libnvnmos.so 2>&1) || { echo \"\$libraries\"; exit 1; }
    ! printf '%s\n' \"\$libraries\" | grep -E 'not found|undefined symbol' || exit 1
    for name in libdns_sd.so.1 libavahi-client.so.3 libavahi-common.so.3; do
        printf '%s\n' \"\$libraries\" | grep -q \"\$name => /\" || { echo \"not loaded: \$name\"; exit 1; }
    done"

# Avahi's functions start with avahi_, and its client code names the D-Bus
# interfaces org.freedesktop.Avahi.*. The pattern has to match Avahi's own
# library, or it would prove nothing about the other files.
avahi_code='avahi_[a-z]|org[.]freedesktop[.]Avahi'
check "no Avahi object code in libnvnmos.so or another file of the airchain build" "
    grep -qaE '$avahi_code' /usr/lib/*/libavahi-client.so.3 || { echo 'no match in Avahi itself'; exit 1; }
    for file in /usr/lib/libnvnmos.so /usr/lib/libmxl.so /usr/lib/gstreamer-1.0/libgstnmos.so \
        /usr/lib/gstreamer-1.0/libgstmxl.so /usr/local/bin/nvnmosd /usr/bin/mxl-info \
        /usr/local/bin/settings-wrapper; do
        test -s \$file || { echo \"missing: \$file\"; exit 1; }
        ! grep -qaE '$avahi_code' \$file || { echo \"Avahi code in \$file\"; exit 1; }
    done"

# --- Programs ----------------------------------------------------------

for element in nmossink nmossrc mxlsink mxlsrc; do
    check "gst-inspect-1.0 finds $element" "gst-inspect-1.0 $element >/dev/null"
done
check "nvnmosd --version" "nvnmosd --version"
check "mxl-info --version" "mxl-info --version"
case $target in
    file-loop | file-playlist) check "file-player --help" "file-player --help >/dev/null" ;;
esac

# The wrapper is the entrypoint: it starts nvnmosd and serves the settings
# endpoint on port 8080.
if docker run -d --name "$container" "$image" >/dev/null; then
    answer=""
    for _ in $(seq 1 30); do
        answer=$(docker exec "$container" bash -c '
            exec 3<>/dev/tcp/127.0.0.1/8080 &&
            printf "GET /settings HTTP/1.0\r\nHost: localhost\r\n\r\n" >&3 &&
            head -n 1 <&3' 2>/dev/null) && [ -n "$answer" ] && break
        sleep 1
    done
    if printf '%s' "$answer" | grep -q '^HTTP/[0-9.]* 200'; then
        echo "ok    the wrapper starts and answers GET /settings"
    else
        echo "FAIL  the wrapper starts and answers GET /settings"
        docker logs "$container" 2>&1 | tail -n 20 | sed 's/^/      /'
        failures=$((failures + 1))
    fi
else
    echo "FAIL  the image starts"
    failures=$((failures + 1))
fi
cleanup

counts=$(docker run --rm --entrypoint /bin/sh "$image" -c "
    for group in vcpkg conan cargo; do
        printf '%s %s, ' \$group \$(grep -c \"Texts: *$L/\$group/\" $INDEX 2>/dev/null || echo 0)
    done")
echo "Components with licence texts: ${counts%, }"

if [ "$failures" -ne 0 ]; then
    echo "$image: $failures check(s) failed"
    exit 1
fi
echo "$image: all checks passed"
