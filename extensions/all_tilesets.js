// Tiledの拡張。どのマップを開いても、右下の「タイルセット」に assets/tilesets の
// .tsx が全部並ぶようにする。マップを画面に出したとき、まだ付いていないタイルセットが
// あれば後ろに付け足す(今あるタイルの番号は変わらない)。付け足したマップは、
// 保存するまでタブに * が付く。
//
// rpg.tiled-project の extensionsPath がこのフォルダを指しているので、プロジェクトを
// 開くとTiledが読む。PCごとに最初の1回だけ、Tiledに「有効にするか」を聞かれる。
(function () {
	// readTilesets は .tsx を「外部タイルセット」として読む。tilesetFormat("tsx").read だと
	// ファイルの場所を持たず、マップに埋め込まれてしまう。参照だけを書いたマップを
	// 作って読むと、ほかのマップと同じタイルセットとして扱われる。
	function readTilesets(files) {
		const temp = new Process().getEnv("TEMP").replace(/\\/g, "/") + "/rpg_all_tilesets.tmj"
		const out = new TextFile(temp, TextFile.WriteOnly)
		out.write(JSON.stringify({
			type: "map", version: "1.10", orientation: "orthogonal", infinite: false,
			width: 1, height: 1, tilewidth: 16, tileheight: 16, layers: [],
			// 番号は重ならなければ何でもよい(付け足すときにTiledが振り直す)。
			tilesets: files.map((source, i) => ({ firstgid: 1 + i * 1000000, source })),
		}))
		out.commit()
		try {
			return tiled.mapFormat("json").read(temp).tilesets
		} finally {
			File.remove(temp)
		}
	}

	function addMissingTilesets(map) {
		if (!map || !map.isTileMap || !tiled.projectFilePath) {
			return
		}
		const root = FileInfo.path(tiled.projectFilePath)
		if (!map.fileName.toLowerCase().startsWith((root + "/assets/maps/").toLowerCase())) {
			return
		}
		const dir = root + "/assets/tilesets"
		const have = map.tilesets.map(t => t.fileName.toLowerCase())
		const missing = File.directoryEntries(dir, File.Files)
			.filter(name => name.toLowerCase().endsWith(".tsx"))
			.map(name => dir + "/" + name)
			.filter(file => !have.includes(file.toLowerCase()))
		if (missing.length === 0) {
			return
		}
		for (const tileset of readTilesets(missing)) {
			// 画像が無いなどで読めなかったものは付けない。
			if (tileset.tileCount > 0 && map.addTileset(tileset)) {
				tiled.log("タイルセット " + tileset.name + " を " + FileInfo.fileName(map.fileName) + " に付けました")
			}
		}
	}

	tiled.activeAssetChanged.connect(addMissingTilesets)
	addMissingTilesets(tiled.activeAsset)
})()
