import yaml
import os

class YamlFile:
    """ An exposed yaml file """
    name = "yaml file"

    def __init__(self, meta, cwd):
        assert "path" in meta
        self._path = cwd.joinpath(meta["path"])

        self._init_mtime = None
        if self._path.exists():
            self._init_mtime = self._path.stat().st_mtime

        assert "content" in meta
        self._content = meta["content"]

    def make(self):
        """ Output the content file """
        new_file = self._path.parent / (self._path.name + ".new")
        if os.path.exists(os.path.dirname(new_file)) is False:
            os.makedirs(os.path.dirname(new_file))
        with open(new_file, "w", encoding="utf-8") as f:
            yaml.dump(self._content, f, default_flow_style=False)
            f.flush()

        # DONOT dump to the target file directly, because we need to
        # make sure clients will read the whole file
        new_file.rename(self._path)
