use anyhow::{Context, Result, bail, ensure};
use std::collections::BTreeMap;
use std::hash::{DefaultHasher, Hash, Hasher};
use std::io::Write;
use std::path::{Path, PathBuf};
use std::process::Command;
use std::{env, fs};
use wasm_bindgen_cli_support::Bindgen;

const TARGET: &str = "wasm32-unknown-unknown";

struct Options {
    release: bool,
    out: PathBuf,
}

fn options(web: &Path) -> Result<Options> {
    let mut o = Options { release: true, out: web.join("../server/internal/site/dist") };
    let mut args = env::args().skip(1);
    while let Some(a) = args.next() {
        match a.as_str() {
            "--dev" => o.release = false,
            "--out" => o.out = args.next().context("--out needs a folder")?.into(),
            other => bail!("unknown option {other}, use --dev or --out FOLDER"),
        }
    }
    Ok(o)
}

fn main() -> Result<()> {
    let web = Path::new(env!("CARGO_MANIFEST_DIR")).parent().context("no parent folder")?.to_path_buf();
    let o = options(&web)?;
    let app = web.join("app");
    let wasm = compile(&web, o.release)?;
    let (js, wasm) = bind(&wasm, o.release)?;

    let mut site = Site::default();
    site.files.insert(".keep".into(), Vec::new());
    for font in files(&app.join("fonts"), "woff2")? {
        site.hashed(&name(&font), fs::read(&font)?);
    }
    let mut css = String::new();
    for sheet in files(&app.join("styles"), "css")? {
        css += &fs::read_to_string(sheet)?;
    }
    let css = site.linked(&if o.release { squeeze(&css) } else { css });
    site.hashed("app.css", css.into_bytes());
    site.hashed("app.wasm", wasm);
    site.hashed("app.js", js.into_bytes());
    let boot = site.linked(&fs::read_to_string(app.join("static/boot.js"))?);
    site.hashed("boot.js", boot.into_bytes());
    for file in files(&app.join("static"), "")? {
        let file_name = name(&file);
        match file_name.as_str() {
            "boot.js" => {}
            "index.html" => {
                let page = site.linked(&fs::read_to_string(&file)?);
                ensure!(!page.contains("/assets/app."), "the page still points to a file without a hash");
                site.files.insert(file_name, page.into_bytes());
            }
            _ => {
                site.files.insert(file_name, fs::read(&file)?);
            }
        }
    }
    site.write(&o.out, o.release)
}

fn compile(web: &Path, release: bool) -> Result<PathBuf> {
    let mut cargo = Command::new(env::var_os("CARGO").unwrap_or_else(|| "cargo".into()));
    cargo.current_dir(web).args(["build", "-p", "rokad-app", "--target", TARGET, "--locked"]);
    if release {
        cargo.arg("--release");
    }
    ensure!(cargo.status()?.success(), "the app did not compile");
    let target = env::var_os("CARGO_TARGET_DIR").map_or_else(|| web.join("target"), PathBuf::from);
    Ok(target.join(TARGET).join(if release { "release" } else { "debug" }).join("rokad-app.wasm"))
}

fn bind(wasm: &Path, release: bool) -> Result<(String, Vec<u8>)> {
    let mut out = Bindgen::new()
        .input_path(wasm)
        .web(true)?
        .typescript(false)
        .omit_default_module_path(true)
        .keep_debug(!release)
        .remove_name_section(release)
        .remove_producers_section(true)
        .generate_output()?;
    let js = out.js().to_string();
    Ok((js, out.wasm_mut().emit_wasm()))
}

fn files(folder: &Path, extension: &str) -> Result<Vec<PathBuf>> {
    let mut out: Vec<PathBuf> = fs::read_dir(folder)?.map(|e| e.map(|e| e.path())).collect::<Result<_, _>>()?;
    out.retain(|p| p.is_file() && (extension.is_empty() || p.extension().is_some_and(|e| e == extension)));
    out.sort();
    Ok(out)
}

fn name(path: &Path) -> String {
    path.file_name().unwrap_or_default().to_string_lossy().into_owned()
}

fn squeeze(css: &str) -> String {
    let mut out = String::with_capacity(css.len());
    for line in css.lines().map(str::trim).filter(|l| !l.is_empty()) {
        out += line;
        if line.ends_with([',', '>']) || !line.ends_with(['{', '}', ';']) {
            out.push(' ');
        }
    }
    out
}

#[derive(Default)]
struct Site {
    files: BTreeMap<String, Vec<u8>>,
    links: Vec<(String, String)>,
}

impl Site {
    fn hashed(&mut self, name: &str, body: Vec<u8>) {
        let mut h = DefaultHasher::new();
        body.hash(&mut h);
        let (stem, extension) = name.rsplit_once('.').unwrap_or((name, ""));
        let to = format!("assets/{stem}-{:010x}.{extension}", h.finish() >> 24);
        self.links.push((format!("/assets/{name}"), format!("/{to}")));
        self.files.insert(to, body);
    }

    fn linked(&self, text: &str) -> String {
        self.links.iter().fold(text.to_string(), |t, (from, to)| t.replace(from, to))
    }

    fn write(&self, out: &Path, pack: bool) -> Result<()> {
        if out.exists() {
            fs::remove_dir_all(out)?;
        }
        fs::create_dir_all(out.join("assets"))?;
        let mut total = (0, 0);
        for (name, body) in &self.files {
            fs::write(out.join(name), body)?;
            let packs = !name.ends_with("woff2") && !name.ends_with("png") && !body.is_empty();
            if !pack || !packs {
                continue;
            }
            let mut br = Vec::new();
            brotli::BrotliCompress(&mut body.as_slice(), &mut br, &brotli::enc::BrotliEncoderParams { quality: 11, ..Default::default() })?;
            let mut gz = flate2::write::GzEncoder::new(Vec::new(), flate2::Compression::best());
            gz.write_all(body)?;
            total = (total.0 + body.len(), total.1 + br.len());
            println!("{name:<34} {:>8} {:>8} packed", body.len(), br.len());
            fs::write(out.join(format!("{name}.br")), br)?;
            fs::write(out.join(format!("{name}.gz")), gz.finish()?)?;
        }
        println!("{} files in {}, {} KB, {} KB packed", self.files.len(), out.display(), total.0 / 1024, total.1 / 1024);
        Ok(())
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn squeezes_without_changing_meaning() {
        assert_eq!(squeeze("a{\n  color:red;\n  margin:0 1px\n}\n\n.b,\n.c > d{x:y}\n"), "a{color:red;margin:0 1px }.b, .c > d{x:y}");
    }

    #[test]
    fn links_follow_the_hash() {
        let mut s = Site::default();
        s.hashed("app.js", b"one".to_vec());
        let page = s.linked("<script src=/assets/app.js>");
        assert!(page.starts_with("<script src=/assets/app-") && page.ends_with(".js>"));
        let mut other = Site::default();
        other.hashed("app.js", b"two".to_vec());
        assert_ne!(other.linked("/assets/app.js"), s.linked("/assets/app.js"));
    }
}
