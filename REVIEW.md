# repostd review notes

- The Renovate preset (`default.json`) updates only files a repo owns.
  A custom manager that matches a managed file opens a bump that
  `managed.files` fails and `repocheck sync` reverts.
