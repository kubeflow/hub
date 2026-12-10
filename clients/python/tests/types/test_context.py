from typing import Any

from model_registry.types.contexts import ModelVersion, RegisteredModel


def test_model_version_repr():
    """Test the repr of a ModelVersion, with name to the front, ensuring other fields are also present"""
    mv = ModelVersion(name="Version 1", id="123", author="test_author", description="test_description")
    print(mv)
    assert str(mv).startswith("name='Version 1'")
    assert "id='123'" in str(mv)
    assert "author='test_author'" in str(mv)
    assert "description='test_description'" in str(mv)
    print(repr(mv))
    assert repr(mv).startswith("ModelVersion(name='Version 1'")
    assert "id='123'" in str(mv)
    assert "author='test_author'" in str(mv)
    assert "description='test_description'" in str(mv)

    # Test with empty name, not really used in practice but to increase coverage
    mv = ModelVersion(name="", id="123", author="test_author", description="test_description")
    print(mv)
    assert str(mv).startswith("name=''")
    assert "id='123'" in str(mv)
    assert "author='test_author'" in str(mv)
    assert "description='test_description'" in str(mv)
    print(repr(mv))
    assert repr(mv).startswith("ModelVersion(name=''")
    assert "id='123'" in str(mv)
    assert "author='test_author'" in str(mv)
    assert "description='test_description'" in str(mv)


def test_registered_model_repr():
    """Test the repr of a RegisteredModel, with name to the front, ensuring other fields are also present"""
    rm = RegisteredModel(name="Model 1", id="123", owner="test_owner", description="test_description")
    print(rm)
    assert str(rm).startswith("name='Model 1'")
    assert "id='123'" in str(rm)
    assert "owner='test_owner'" in str(rm)
    assert "description='test_description'" in str(rm)
    print(repr(rm))
    assert repr(rm).startswith("RegisteredModel(name='Model 1'")
    assert "id='123'" in str(rm)
    assert "owner='test_owner'" in str(rm)
    assert "description='test_description'" in str(rm)

    # Test with empty name, not really used in practice but to increase coverage
    rm = RegisteredModel(name="", id="123", owner="test_owner", description="test_description")
    print(rm)
    assert str(rm).startswith("name=''")
    assert "id='123'" in str(rm)
    assert "owner='test_owner'" in str(rm)
    assert "description='test_description'" in str(rm)
    print(repr(rm))
    assert repr(rm).startswith("RegisteredModel(name=''")
    assert "id='123'" in str(rm)
    assert "owner='test_owner'" in str(rm)
    assert "description='test_description'" in str(rm)


def test_map_custom_properties_none_is_omitted():
    """None means the field is not sent, so the server keeps existing properties."""
    assert ModelVersion(name="v1", author="a")._map_custom_properties() is None
    assert RegisteredModel(name="rm")._map_custom_properties() is None


def test_map_custom_properties_empty_is_sent():
    """An empty mapping must be sent so update() can clear all custom properties."""
    mv = ModelVersion(name="v1", author="a", custom_properties={})
    assert mv._map_custom_properties() == {}
    assert mv.update().custom_properties == {}

    rm = RegisteredModel(name="rm", custom_properties={})
    assert rm._map_custom_properties() == {}
    assert rm.update().custom_properties == {}


def _server_model_version(custom_properties):
    from mr_openapi import ModelVersion as ModelVersionBaseModel

    mv = ModelVersionBaseModel.from_dict(
        {
            "id": "1",
            "name": "v1",
            "state": "LIVE",
            "registeredModelId": "1",
            "customProperties": custom_properties,
        }
    )
    assert mv
    return mv


def _sent_properties(mv: ModelVersion) -> dict[str, Any]:
    props = mv.update().custom_properties
    assert props is not None
    return {k: v.actual_instance for k, v in props.items()}


_STRUCT = {"metadataType": "MetadataStructValue", "struct_value": "eyJhIjogMX0="}


def test_update_keeps_struct_custom_property_type():
    """A struct property read from the server is sent back as a struct, not a string."""
    mv = ModelVersion.from_basemodel(
        _server_model_version({"cfg": _STRUCT, "s": {"metadataType": "MetadataStringValue", "string_value": "x"}})
    )
    mv.description = "changed"
    props = _sent_properties(mv)
    assert props["cfg"].metadata_type == "MetadataStructValue"
    assert props["cfg"].struct_value == _STRUCT["struct_value"]
    assert props["s"].metadata_type == "MetadataStringValue"


def test_update_struct_custom_property_changed_or_removed():
    """A struct property the user changed is sent as the new value; a removed one is not sent."""
    mv = ModelVersion.from_basemodel(_server_model_version({"cfg": _STRUCT, "old": _STRUCT}))
    mv.custom_properties = {"cfg": "plain"}
    props = _sent_properties(mv)
    assert props["cfg"].metadata_type == "MetadataStringValue"
    assert props["cfg"].string_value == "plain"
    assert "old" not in props
