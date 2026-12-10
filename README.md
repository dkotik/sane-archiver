# Sane Archiver (Deprecated)

**This is the author's first open source project. The following tools are far superior and must be used instead of the Sane Archiver:**

- [Vykar](https://github.com/borgbase/vykar)
- [Kopia](https://github.com/kopia/kopia)
- [Age](https://github.com/filosottile/age)

Sane Archiver is a simple command line utility for making encrypted archives. Rsync is [still one of the most common tools](https://www.tecmint.com/linux-system-backup-tools/) for making and moving backups, which indicates the need for a simpler tool that builds encrypted archives and integrates well with other command line tools.

## Usage

```bash
sane-archiver keygen
sane-archiver pack [FILE|DIRECTORY]... --key [PUBLICKEY]
sane-archiver unpack [FILE.sane1]... --key [PRIVATEKEY]
sane-archiver --help [keygen|pack|unpack]
```

    Options:
     -o, --output       Output to this file or path.
     -f, --force        Overwrite any files that already exist.
     -w, --warn <GB>    Warn if the disk is running low on space.
     -l, --leave <X>    Delete all *.sane1 files except X most
                        modified most recently.

     Defaults:
       --output defaults to {year}-{month}-{day}-{md5}.[sane1|zip]
       --key [PUBLICKEY] defaults to $ENV[SaneArchiverPublicKey]
       --warn defaults to 2, issuing a warning under 2GB of free space

**Pro tip:** If you type one space character before running a terminal command, that command will not be recorded in your bash history. This can help protect your keys from prying eyes.

## Features

- **No Artifacts**. Archiver produces files that appear to contain entirely
  random-generated data without any markings or artifacts. Stream cipher is used to
  encrypt the containing data. If a produced archive file
  ends up in the hands of a malicious actor, it will be difficult to determine
  how the file was created just by looking at its contents or its size. Do not forget to change
  the default file-naming scheme by using `--output {hash}.extension` command line argument.

- **Git Archive Support**. Archiver detects folders that contain Git repositories and archives
  all Git branches as separate \*.tar balls. (Requires Git to be installed on the machine!)

- **S3 Upload**. Archiver can attempt to upload the resulting file to AWS S3 upon completion.
  Use `--upload s3://<credentialID>:<credentialSecret>@<awsRegion>/<bucket>/<path>` parameter.
  Note that the local copy of the file will be retained. You can protect your disk from filling up by accident by setting `--output /tmp/{hash}.tmp`.

- **Includes MD5 Hash In Output**. By default, generated files include MD5 hash in their name.
  Thus, checking for bit-rot errors is as trivial as running `md5sum .`

- **File System Warnings**. Archiver will print a warning if the target file system
  is running low on available storage space. By default, the warning is printed when there
  are less than 2GB of space remains. You can change the warning threshold by passing
  `--warn [INTEGER]` as a command line argument.

## Roadmap

- Check if s3://URL is a directory, UploadS3 does not work if URL points to a directory.
- Checksum --md5 command.
- Support git sub-modules for archiving. Currently they are ignored.
- [Stash git changes](https://stackoverflow.com/questions/2766600/git-archive-of-repository-with-uncommitted-changes) before making an archive.
- Add support for Windows (Linux and MacOS are both supported).
- Display progress percentage when running through files and when uploading.

## License

Sane Archiver is distributed under Apache License.
