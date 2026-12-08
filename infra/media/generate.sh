#!/bin/sh
set -eu
root=/media/generated
mkdir -p "$root/sample-vod-1" "$root/sample-vod-2" "$root/sample-live-1"
ffmpeg -version > "$root/ffmpeg-version.txt"
for number in 1 2; do
  duration=120
  frequency=440
  if [ "$number" = 2 ]; then duration=180; frequency=660; fi
  target="$root/sample-vod-$number"
  if [ ! -s "$target/index.m3u8" ]; then
    ffmpeg -hide_banner -loglevel warning -y \
      -f lavfi -i "testsrc2=size=1280x720:rate=30" \
      -f lavfi -i "sine=frequency=$frequency:sample_rate=48000" \
      -t "$duration" -vf "drawtext=fontfile=/fonts/IBMPlexMono-Regular.ttf:text='%{pts\\:hms}':x=20:y=20:fontsize=36:fontcolor=white:box=1:boxcolor=black" \
      -c:v libx264 -preset veryfast -pix_fmt yuv420p -g 60 -sc_threshold 0 -c:a aac -b:a 96k \
      -f hls -hls_time 2 -hls_playlist_type vod -hls_segment_filename "$target/segment-%05d.ts" "$target/index.m3u8"
  fi
done
(cd "$root" && find sample-vod-1 sample-vod-2 -type f -exec sha256sum {} \; > media-sha256.txt)
# Generated signals only; the monotonically moving 120s playlist supplies program dates and no external source.
# Increment generation on every restart so the gateway can fence incompatible live timelines.
date -u '+%Y-%m-%dT%H:%M:%SZ' > "$root/sample-live-1/generation.txt"
exec ffmpeg -hide_banner -loglevel warning -y -re -f lavfi -i "testsrc2=size=1280x720:rate=30" \
 -f lavfi -i "sine=frequency=880:sample_rate=48000" \
 -vf "drawtext=fontfile=/fonts/IBMPlexMono-Regular.ttf:text='%{localtime}':x=20:y=20:fontsize=36:fontcolor=white:box=1:boxcolor=black" \
 -c:v libx264 -preset veryfast -pix_fmt yuv420p -g 60 -sc_threshold 0 -c:a aac -b:a 96k \
 -f hls -hls_time 2 -hls_list_size 60 -hls_delete_threshold 1 -hls_flags delete_segments+program_date_time+temp_file \
 -hls_start_number_source epoch -hls_segment_filename "$root/sample-live-1/segment-%010d.ts" "$root/sample-live-1/index.m3u8"
