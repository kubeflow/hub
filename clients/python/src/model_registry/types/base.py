"""Base types for model registry."""

from __future__ import annotations

from abc import ABC, abstractmethod
from collections.abc import Mapping, Sequence
from typing import Any, get_args

from pydantic import BaseModel, ConfigDict, PrivateAttr
from typing_extensions import Self

from mr_openapi.models.metadata_value import MetadataValue

SupportedTypes = bool | int | float | str

# Metadata types the client can build from a Python value. Others (struct, proto)
# are read as plain values and must be sent back with their original type.
_NATIVE_METADATA_TYPES = {
    "MetadataBoolValue",
    "MetadataIntValue",
    "MetadataDoubleValue",
    "MetadataStringValue",
}


class BaseResourceModel(BaseModel, ABC):
    """Abstract base type for protos.

    This is a type defining common functionality for all types representing Model Registry resources,
    such as Artifacts, Contexts, and Executions.

    Attributes:
        id: Object ID. Auto-assigned when put on the server.
        name: Name of the object.
        description: Description of the object.
        external_id: Customizable ID. Has to be unique among instances of the same type.
        create_time_since_epoch: Seconds elapsed since object creation time, measured against epoch.
        last_update_time_since_epoch: Seconds elapsed since object last update time, measured against epoch.
    """

    model_config = ConfigDict(protected_namespaces=())

    id: str | None = None
    description: str | None = None
    external_id: str | None = None
    create_time_since_epoch: str | None = None
    last_update_time_since_epoch: str | None = None
    custom_properties: Mapping[str, SupportedTypes] | None = None
    _raw_custom_properties: dict[str, MetadataValue] = PrivateAttr(default_factory=dict)

    @abstractmethod
    def create(self, **kwargs) -> Any:
        """Convert the object to a create request."""

    @abstractmethod
    def update(self, **kwargs) -> Any:
        """Convert the object to an update request."""

    @classmethod
    @abstractmethod
    def from_basemodel(cls, source: Any) -> Any:
        """Create a new object from a BaseModel object."""

    def _map_custom_properties(
        self,
    ) -> dict[str, MetadataValue] | None:
        """Map properties from Python to proto.

        Args:
            py_props: Python properties.
            mlmd_props: Proto properties, will be modified in place.
        """
        # None means "not set", so the server keeps what it has. An empty mapping
        # is sent as-is so update() can clear every custom property.
        if self.custom_properties is None:
            return None

        def get_meta_type(v: SupportedTypes) -> str:
            if isinstance(v, float):
                return "double"
            if isinstance(v, str):
                return "string"
            return type(v).__name__.lower()

        def get_meta_value(v: SupportedTypes) -> MetadataValue:
            type = get_meta_type(v)
            v = str(v) if isinstance(v, int) and not isinstance(v, bool) else v
            return MetadataValue.from_dict(
                {
                    f"{type}_value": v,
                    "metadataType": f"Metadata{type.capitalize()}Value",
                }
            )

        dest = {}
        for key, value in self.custom_properties.items():
            if value is None:
                continue
            dest[key] = self._unchanged_raw_custom_property(key, value) or get_meta_value(value)
        return dest

    @classmethod
    def _unmap_custom_properties(cls, custom_properties: dict[str, MetadataValue]) -> dict[str, SupportedTypes]:
        def get_meta_value(meta: Any) -> SupportedTypes:
            type_name = meta.metadata_type[8:-5].lower()
            # Metadata type names are in the format Metadata<Type>Value
            v = getattr(meta, f"{type_name}_value")
            if type_name == "int":
                return int(v)
            return v

        return {
            name: value
            for name, meta_value in custom_properties.items()
            if isinstance(
                value := get_meta_value(meta_value.actual_instance),
                get_args(SupportedTypes),
            )
        }

    def _unchanged_raw_custom_property(self, key: str, value: SupportedTypes) -> MetadataValue | None:
        """Return the server value for an unchanged struct/proto property, to keep its type."""
        raw = self._raw_custom_properties.get(key)
        if raw is not None and self._unmap_custom_properties({key: raw}).get(key) == value:
            return raw
        return None

    def _keep_raw_custom_properties(self, custom_properties: dict[str, MetadataValue] | None) -> Self:
        """Remember server values whose metadata type the client can't rebuild."""
        self._raw_custom_properties = {
            key: meta
            for key, meta in (custom_properties or {}).items()
            if meta.actual_instance is not None and meta.actual_instance.metadata_type not in _NATIVE_METADATA_TYPES
        }
        return self

    def _props_as_dict(self, exclude: Sequence[str] | None = None, alias: bool = False) -> dict[str, Any]:
        exclude = exclude or []
        return {k: getattr(self, k) for k in self.model_json_schema(alias).get("properties", {}) if k not in exclude}

    def __repr_str__(self, join_str: str) -> str:
        """Represent the object as a string."""
        result = []
        for a, v in self.__repr_args__():
            if a is None:
                result.append(repr(v))
            elif a == "name":
                result.insert(0, f"{a}={v!r}")
            else:
                result.append(f"{a}={v!r}")
        return join_str.join(result)
