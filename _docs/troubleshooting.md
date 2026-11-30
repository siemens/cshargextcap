# Troubleshooting

## Debug Logging

The plugin logs to stderr, which Wireshark shows only in case of errors. To get
detailed debug logging:

- `--debug` enables debug-level logging to stderr.
- `--debug-file=<path>` appends debug-level logging to the specified file,
  creating it if necessary.
- alternatively, set the `CSHARK_LOG` environment variable to the log file path
  before starting Wireshark; `--debug-file` takes precedence.

Wireshark starts the plugin itself, so set `CSHARK_LOG` in the environment
that you start Wireshark from. For instance, on Linux and macOS:

```bash
CSHARK_LOG=/tmp/cshargextcap.log wireshark
```

On Windows, in PowerShell:

```powershell
$env:CSHARK_LOG = "$env:TEMP\cshargextcap.log"
& "C:\Program Files\Wireshark\Wireshark.exe"
```

For logging in to Industrial Edge devices, see also its
[troubleshooting](iedlogin?id=troubleshooting) section.
