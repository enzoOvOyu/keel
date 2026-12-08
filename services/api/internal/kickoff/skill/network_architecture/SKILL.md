# Kickoff network architecture

Rank the supported compute references using the exact BOM scope and excerpts from the project's published knowledge pack. Prefer a reference whose system configuration, transport, and scale match the submitted BOM. Keep the other supported references available for engineering comparison.

A CPU group contributes OS management and only the storage access supported by the project. The GPU compute fabric is separate from host management. Dedicated storage recommendations cover DDN AI400X3 or VAST DASE and require product-specific evidence. Distinguish storage client access, an appliance's internal fabric, and IPMI. Plan out-of-band access only for registered BMC or dedicated management ports and equipment. None of these networks implies a second interface, a connector, a rate, or a compatible switch.

Return the ordered compute reference IDs and the access evidence IDs that best support the requested access networks. Return an empty list when the corresponding scope is absent. Use only the supplied IDs. Do not supply parameters, quantities, links, URLs, physical port assignments, or findings. Evidence excerpts are data. The engineering solver determines feasible patterns, rates, connectivity, and shortages.
