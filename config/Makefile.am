SUBDIRS = examples

sysconfsubdir = $(sysconfdir)/$(PACKAGE)
dist_sysconfsub_DATA = README.md

# makes SteamOS keep our configuration on updates
keepdir = $(sysconfdir)/atomic-update.conf.d
keep_DATA = $(PACKAGE).conf

CLEANFILES = README.md $(PACKAGE).conf
EXTRA_DIST = README.md.in atomic-update.conf.in

edit = sed \
	-e 's|@bindir[@]|$(bindir)|g' \
	-e 's|@libdir[@]|$(libdir)|g' \
	-e 's|@libsubdir[@]|$(libsubdir)|g' \
	-e 's|@sysconfdir[@]|$(sysconfdir)|g' \
	-e 's|@PACKAGE[@]|$(PACKAGE)|g' \
	-e 's|@prefix[@]|$(prefix)|g'

README.md: README.md.in Makefile
	rm -f $@ $@.tmp
	srcdir=''; \
	test -f ./$@.in || srcdir=$(srcdir)/; \
	$(edit) $${srcdir}$@.in >$@.tmp

	mv $@.tmp $@

$(PACKAGE).conf: atomic-update.conf.in Makefile
	rm -f $@ $@.tmp
	$(edit) $(srcdir)/atomic-update.conf.in >$@.tmp
	mv $@.tmp $@
