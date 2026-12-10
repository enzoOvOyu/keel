const names: Record<string, string> = {
    "dgx-gb300-xdr": "DGX GB300 SuperPOD · Quantum-X800",
    "dgx-b300-xdr": "DGX B300 SuperPOD · Quantum-X800",
    "dgx-b300-spectrum": "DGX B300 SuperPOD · Spectrum-X",
    "hgx-h100-ra11859": "HGX H100 NVL8 · NCP Spectrum-X",
    "hgx-h200-ra11859": "HGX H200 NVL8 · NCP Spectrum-X",
    "hgx-b200-ra11859": "HGX B200 NVL8 · NCP Spectrum-X",
    "hgx-b300-ncp-spectrum": "HGX B300 NVL8 · NCP Spectrum-X",
    "hgx-b300": "HGX B300 AI Factory",
    "hgx-h100-h200-b200": "HGX H100 / H200 / B200 AI Factory",
    "gb300-nvl72": "GB300 NVL72 AI Factory",
    "gb200-nvl72": "DGX GB200 SuperPOD",
    "vera-rubin-nvl72-enterprise": "Vera Rubin NVL72 · Enterprise Spectrum-X",
    "vera-rubin-nvl72-ncp": "Vera Rubin NVL72 · NCP Spectrum-X",
    "vera-rubin-nvl72-ncp-dual": "Vera Rubin NVL72 · Spectrum-X A/B",
    "vera-rubin-nvl72-ncp-xdr": "Vera Rubin NVL72 · NCP InfiniBand",
    "dgx-h100-superpod-ib": "DGX H100 SuperPOD",
    "dgx-h200-superpod-ib": "DGX H200 SuperPOD",
    "dgx-b200-superpod-ib": "DGX B200 SuperPOD",
  };

export function computeReferenceName(id: string) { return names[id] ?? id; }
