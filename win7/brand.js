// 给外壳换上软件自己的图标和名称
const fs = require('fs');
(async () => {
  const R = await import(require.resolve('resedit', { paths: [process.env.NODE_PATH || __dirname, process.cwd()] }));
  const [, , src, dst, ver] = process.argv, exe = R.NtExecutable.from(fs.readFileSync(src)), res = R.NtExecutableResource.from(exe);
  const ico = R.Data.IconFile.from(fs.readFileSync(__dirname + '/../build/app.ico'));
  for (const g of R.Resource.IconGroupEntry.fromEntries(res.entries)) R.Resource.IconGroupEntry.replaceIconsForResource(res.entries, g.id, g.lang, ico.icons.map((i) => i.data));
  const v = R.Resource.VersionInfo.fromEntries(res.entries)[0], [a, b, c] = ver.split('.').map(Number);
  v.setFileVersion(a, b, c, 0, 1033); v.setProductVersion(a, b, c, 0, 1033);
  v.setStringValues(v.getAllLanguagesForStringValues()[0], { FileDescription: '招标信息采集器', ProductName: '招标信息采集器', CompanyName: '', LegalCopyright: '', InternalName: 'ZhaobiaoCaiji', OriginalFilename: 'ZhaobiaoCaiji.exe' });
  v.outputToResourceEntries(res.entries); res.outputResource(exe); fs.writeFileSync(dst, Buffer.from(exe.generate()));
})().catch((e) => { console.error(e); process.exit(1); });
