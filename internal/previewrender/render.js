// This code is trusted application code. req.Source is always data.
globalThis.xggitRender = async function(req) {
  const host = document.getElementById('drawing');
  host.replaceChildren();
  let source = req.Source;
  if (req.Kind === 'mermaid') {
    const m = globalThis.xggitMermaid;
    m.initialize({startOnLoad:false, securityLevel:'strict', suppressErrorRendering:true,
      theme:req.Dark ? 'dark' : 'default', htmlLabels:false, markdownAutoWrap:false,
      maxTextSize:65536, maxEdges:500,
      secure:['secure','securityLevel','startOnLoad','maxTextSize','maxEdges',
        'suppressErrorRendering','htmlLabels','markdownAutoWrap','flowchart','theme','themeCSS'],
      flowchart:{htmlLabels:false, useMaxWidth:false}});
    const rendered = await m.render('diagram', source, host);
    source = rendered.svg;
  }
  try {
    const doc = new DOMParser().parseFromString(source,'image/svg+xml');
    if (doc.querySelector('parsererror') || doc.documentElement.localName !== 'svg')
      throw new Error('Invalid SVG');
    const svg = doc.documentElement;
    // SVG inside an Image is inert. Also reject external resource references
    // explicitly; the renderer has no access to repository files or the network.
    for (const el of [svg,...svg.querySelectorAll('*')]) {
      if (['script','foreignObject','iframe','object','embed'].includes(el.localName))
        throw new Error('Unsupported active or HTML SVG content');
      for (const attr of [...el.attributes]) {
        if (attr.localName.startsWith('on')) el.removeAttributeNode(attr);
        if (attr.localName === 'href' && attr.value && !attr.value.startsWith('#') &&
            !attr.value.startsWith('data:image/')) throw new Error('External SVG resource');
      }
    }
    svg.setAttribute('xmlns','http://www.w3.org/2000/svg');
    const vb = (svg.getAttribute('viewBox') || '').trim().split(/[\s,]+/).map(Number);
    const size = v => /^\d+(\.\d+)?(px)?$/.test(v||'') ? parseFloat(v) : 0;
    const width = size(svg.getAttribute('width')) || (vb.length===4 ? vb[2] : 0) || 800;
    const height = size(svg.getAttribute('height')) || (vb.length===4 ? vb[3] : 0) || 600;
    if (!Number.isFinite(width) || !Number.isFinite(height) || width<=0 || height<=0)
      throw new Error('Invalid image size');
    if (!svg.getAttribute('viewBox')) svg.setAttribute('viewBox',`0 0 ${width} ${height}`);
    const ratio = req.PixelRatio === 2 ? 2 : 1;
    const scale = Math.min(ratio,4096/width,4096/height,Math.sqrt(24000000/(width*height)));
    const w=Math.max(1,Math.ceil(width*scale)), h=Math.max(1,Math.ceil(height*scale));
    svg.setAttribute('width',String(w)); svg.setAttribute('height',String(h));
    const blob = new Blob([new XMLSerializer().serializeToString(svg)],{type:'image/svg+xml'});
    const url = URL.createObjectURL(blob);
    try {
      const img = new Image();
      await new Promise((resolve,reject)=>{img.onload=resolve;img.onerror=()=>reject(new Error('SVG image decode failed'));img.src=url;});
      const canvas=document.createElement('canvas');canvas.width=w;canvas.height=h;
      try {
        canvas.getContext('2d').drawImage(img,0,0,w,h);
        return canvas.toDataURL('image/png');
      } finally {
        // WebKit may retain a detached canvas until the next collection.
        // Release its backing pixels as soon as the PNG is encoded.
        canvas.width=0; canvas.height=0;
      }
    } finally {URL.revokeObjectURL(url);}
  } finally {host.replaceChildren();}
};
