# dbbuild: the knowledge database builder

`doc`, `search`, `help` and `truth`'s cross-check read a SQLite database built from your own Max install:

```bash
python3 dbbuild/build_max_db.py --all --max-path /Applications/Max.app --output max_objects.db
./max9cli db install max_objects.db
```

It reads what ships inside Max.app: the object reference pages, the user guide, the help patches, and the v8
JavaScript API, which Max's code editor carries as TypeScript declarations (39 classes, 493 methods, 208
properties). Max does not install the Live Object Model reference, so the build downloads its 46 pages from
docs.cycling74.com (about 1 minute; kept in `dbbuild/cache/lom/`, so a rebuild fetches only missing pages). Without
network access the build still finishes, prints a warning, and `lom` stays empty until you rebuild. Rebuild when
Max updates (`max9cli version` says STALE). Python 3.10+, standard library only.
