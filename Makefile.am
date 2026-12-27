SUBDIRS = config scripts

dist_doc_DATA = README.md

EXTRA_DIST = VERSION

# an odd way to say rerun autotools if git metadata changed
Makefile: $(wildcard .git/index)

# baked-in version metadata for source dist
VERSION: $(wildcard .git/index)
	tools/version.sh > $@

dist: VERSION
