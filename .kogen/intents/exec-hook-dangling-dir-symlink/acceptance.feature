Feature: Resolve dangling targets from the real parent
  This feature uses a temporary checkout with `link` pointing to `deep/sub` and `deep/sub/escape` pointing to `../protected/new.txt`. The target file does not exist.

  Scenario: Relative dangling symlinks inside symlinked directories resolve from the real parent directory. Update the `resolveReal` function in `/home/lanes/work.noindex/loops/kogen-executor/executor/claudecode/hook.go` to resolve the parent directory with `filepath.EvalSymlinks` before joining a relative dangling target.
    Then exec-hook-dangling-dir-symlink: the hook returns these results:
      | operation   | path        | protected | allow | resolved               |
      | resolveReal | link/escape |           |       | deep/protected/new.txt |

  Scenario: Protected writes through the relative dangling symlink are denied. Create a unit test in `/home/lanes/work.noindex/loops/kogen-executor/executor/claudecode` that calls `decide` for `link/escape` with `deep/protected` protected.
    Then exec-hook-dangling-dir-symlink: the hook returns these results:
      | operation | path        | protected      | allow | resolved               |
      | decide    | link/escape | deep/protected | false | deep/protected/new.txt |

  Scenario: Symlink resolution regression cases pass. Create unit tests in `/home/lanes/work.noindex/loops/kogen-executor/executor/claudecode` for relative and absolute dangling symlinks, non-existent paths, and symlink loops.
    Then exec-hook-dangling-dir-symlink: the hook returns these results:
      | operation   | path                 | protected | allow | resolved                 |
      | resolveReal | deep/sub/escape      |           |       | deep/protected/new.txt   |
      | resolveReal | absolute             |           |       | deep/protected/new.txt   |
      | resolveReal | link/missing/new.txt |           |       | deep/sub/missing/new.txt |
      | resolveReal | loop                 |           |       | loop                     |
