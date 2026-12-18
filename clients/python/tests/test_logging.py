import subprocess
import sys


def test_import_leaves_root_logger_alone():
    """Importing the client must not configure logging for the host app."""
    code = (
        "import logging\n"
        "import model_registry\n"
        "root = logging.getLogger()\n"
        "assert root.handlers == [], root.handlers\n"
        "assert root.level == logging.WARNING, root.level\n"
        "logging.basicConfig(level=logging.INFO)\n"
        "assert root.level == logging.INFO, root.level\n"
    )
    result = subprocess.run([sys.executable, "-c", code], capture_output=True, text=True)  # noqa: S603
    assert result.returncode == 0, result.stderr
