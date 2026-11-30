const files = import.meta.glob<string>('./local-fonts/*.otf', { query: '?url', import: 'default', eager: true })

export async function loadLocalFonts() {
  await Promise.all([['regular', '400'], ['medium', '500']].map(async ([style, weight]) => {
    const url = files[`./local-fonts/aa-stetica-${style}.otf`]
    if (!url) return
    const face = new FontFace('AA Stetica Local', `url("${url}")`, { weight })
    try {
      document.fonts.add(await face.load())
    } catch (error) {
      console.warn('Could not load local AA Stetica font', error)
    }
  }))
}
