# Puts ComfyUI and its packages on the volume, in a directory of its own for each version, image and list of
# packages: a pod that finds it whole changes nothing, and asks the Internet for nothing.
set -eu
dir="/data/comfyui/$INSTALL_KEY"
# ComfyUI-Manager does not start without it.
mkdir -p /data/custom_nodes
if [ -e "$dir/.installed" ]; then
  echo "ComfyUI $COMFYUI_VERSION is on the volume"
  exit 0
fi
rm -rf "$dir"
mkdir -p "$dir/app"
echo "downloading ComfyUI $COMFYUI_VERSION from $COMFYUI_SOURCE"
python - "$COMFYUI_SOURCE" /tmp/comfyui.tar.gz <<'PY'
import shutil, sys, urllib.request
with urllib.request.urlopen(sys.argv[1], timeout=60) as r, open(sys.argv[2], "wb") as f:
    shutil.copyfileobj(r, f)
PY
tar -xzf /tmp/comfyui.tar.gz -C "$dir/app" --strip-components=1 --no-same-owner
rm /tmp/comfyui.tar.gz
# The image's own packages stay in use, PyTorch among them, which is not downloaded again.
python -m venv --system-site-packages "$dir/venv"
set -- "$@" -r "$dir/app/requirements.txt"
if [ "$COMFYUI_MANAGER" = true ]; then
  # The image has no git: pygit2 is what the manager fetches custom nodes with then.
  set -- "$@" -r "$dir/app/manager_requirements.txt" pygit2
fi
"$dir/venv/bin/python" -m pip install --no-cache-dir --disable-pip-version-check --progress-bar off "$@"
touch "$dir/.installed"
# What an earlier version left.
for old in /data/comfyui/*; do
  [ "$old" = "$dir" ] || rm -rf "$old"
done
echo "ComfyUI $COMFYUI_VERSION is installed"
