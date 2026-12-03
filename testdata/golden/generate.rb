# Generates the golden files with the original Ruby xezat:
#   cd <ruby xezat checkout> && bundle exec ruby -Ilib <this file> <output dir>
require 'xezat'
require 'xezat/command/bump'
require 'xezat/command/announce'
require 'xezat/command/init'
require 'xezat/generator/cmake'
require 'xezat/generator/pkgconfig'
require 'xezat/cygchangelog'
Xezat.logger = Logger.new(File::NULL)
out = ARGV[0]

vars = {
  PN: 'foo', P: 'foo-1.0', PVR: '1.0-1', PR: '1', PV: ['1.0', '1'],
  DESCRIPTION: "Foo is a library for doing foo things, with a long description that wraps\naround.\n",
  SUMMARY: 'Foo library', HOMEPAGE: 'https://example.com/foo',
  pkg_name: %w[foo libfoo1 libfoo-devel]
}
changelog = Xezat::Cygchangelog.new("Port Notes:\n\n----- version 0.9-1 -----\nInitial release.\n\n----- version 0.9-2 -----\nFix a bug.\nAnd another.\n")
changelog[:'1.0-1'] = 'Version bump.'
info = {
  src_uri: ['https://example.com/foo-1.0.tar.gz', 'https://example.com/extra.tar.gz'],
  runtimes: %w[cygwin-3.6.1-1 libfoo1-1.0-1],
  developments: %w[binutils-2.45-1 cygport-0.37-1 gcc-core-14.4.0-1],
  files: {
    foo: ['/usr/bin/foo.exe', '/usr/share/doc/Cygwin/foo.README'],
    libfoo1: ['/usr/bin/cygfoo-1.dll'],
    'libfoo-devel': ['/usr/include/foo.h', '/usr/lib/libfoo.dll.a']
  },
  changelog: changelog
}
File.write(File.join(out, 'README'), Xezat::Command::Bump.new(nil, nil).get_embedded_contents(vars, info))

announce = Xezat::Command::Announce.new(nil, nil)
announce.define_singleton_method(:variables) { |_| vars }
File.write(File.join(out, 'announce'), (capture = StringIO.new; $stdout = capture; announce.execute; $stdout = STDOUT; capture.string))

init = Xezat::Command::Init.new(nil, nil)
tv = { HOMEPAGE: 'https://github.com/${GITHUB_USER}/${PN}', GIT_URI: 'https://github.com/${GITHUB_USER}/${PN}.git' }
File.write(File.join(out, 'cygport-libfoo-bar'), init.get_cygport(tv, 'Libs Devel', nil, 'A description', %w[git meson], 'libfoo-bar.x+y-1.0-1.cygport'))
File.write(File.join(out, 'cygport-foo'), init.get_cygport({}, '', '', '', [], 'foo'))

File.write(File.join(out, 'cmake'), Xezat::Generator::CMake.new(nil, nil).get_cmakelists(vars))
pc = Xezat::Generator::Pkgconfig.new(nil, nil)
File.write(File.join(out, 'pkgconfig'), pc.get_pkg_config(vars.merge(PN: 'libfoo')))
File.write(File.join(out, 'pkgconfig-cmake'), pc.get_cmakelists(vars))

# variables: DESCRIPTION re-wrapping
desc = 'word ' * 30 + 'x' * 100 + ' tail'
File.write(File.join(out, 'word_wrap'), desc.split.join(' ').word_wrap(79))

# runtime packages
bump = Xezat::Command::Bump.new(nil, nil)
bump.define_singleton_method(:invoke_cygport_dep) { |_, _| "*** Info: noise\n  cygwin-3.6.1-1\n  python3-module\n  perl5_040\n\n  zlib0-1.3-1\n" }
File.write(File.join(out, 'runtimes'), bump.get_runtime_packages({ REQUIRES: 'bash' }, { python3: 'python3-3.12-1', perl_base: 'perl_base-5.40-1', bash: 'bash-5.2-1' }, nil).join("\n"))
