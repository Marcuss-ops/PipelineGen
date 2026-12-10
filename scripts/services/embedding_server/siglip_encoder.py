"""SigLIP encoder for the visual endpoints.

`sentence_transformers.SentenceTransformer` cannot host a SigLIP checkpoint:
it does not know the dual text/vision tower layout, falls back to mean
pooling, and then reads a `hidden_size` attribute that `SiglipConfig` does
not have. The visual endpoints only need `encode()` (one string, one PIL
image, or a list of images), `get_sentence_embedding_dimension()` and
`.device`, so this small adapter exposes exactly that surface on top of the
native transformers classes.
"""

from __future__ import annotations

import torch
import torch.nn.functional as F
from transformers import SiglipModel, SiglipProcessor


class SiglipEncoder:
    """Minimal sentence-transformers-compatible wrapper around SiglipModel."""

    def __init__(self, model_name: str, device: str):
        self.device = torch.device(device)
        self.model = SiglipModel.from_pretrained(model_name).to(self.device).eval()
        self.processor = SiglipProcessor.from_pretrained(model_name)
        # SigLIP's pooled text and image features share this width (1152 for
        # so400m); `projection_dim` does not exist on this config version.
        self._dimension = int(self.model.config.text_config.hidden_size)

    def get_sentence_embedding_dimension(self) -> int:
        return self._dimension

    def _move(self, batch):
        return {key: value.to(self.device) for key, value in batch.items()}

    def encode(self, inputs):
        """Return L2-normalized embeddings for text, an image, or images.

        A string uses the text tower; a PIL image or a list of PIL images uses
        the vision tower. The return value is a torch tensor, matching what
        the endpoints call `.tolist()` on.
        """
        single = isinstance(inputs, str) or not isinstance(inputs, (list, tuple))
        with torch.inference_mode():
            if isinstance(inputs, str):
                batch = self.processor(
                    text=[inputs],
                    padding="max_length",
                    truncation=True,
                    return_tensors="pt",
                )
                features = self.model.get_text_features(**self._move(batch))
            elif isinstance(inputs, (list, tuple)):
                batch = self.processor(images=list(inputs), return_tensors="pt")
                features = self.model.get_image_features(**self._move(batch))
            else:
                batch = self.processor(images=inputs, return_tensors="pt")
                features = self.model.get_image_features(**self._move(batch))
        features = F.normalize(features, dim=-1)
        # sentence-transformers returned a 1-D vector for one input and a 2-D
        # matrix for a batch; the endpoints rely on that shape (len(embedding)
        # is the reported dimension).
        return features[0] if single else features
